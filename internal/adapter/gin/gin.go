// Package gin binds generated HTTP endpoints without exposing Gin to controllers.
package gin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"mime"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync"

	"github.com/1111mp/nestix/internal/launch"
	"github.com/1111mp/nestix/route"
	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/render"
)

// Build checks registrations before any lifecycle hook starts.
func Build(prefix string, routes []route.Route) (http.Handler, error) {
	return BuildWithMapper(prefix, routes, nil, Middleware{})
}

type Endpoint struct{ Method, Path string }
type Middleware struct {
	JSONLimit         *int64
	JSONLimits        map[Endpoint]int64
	Interceptors      []route.Interceptor
	RouteInterceptors map[Endpoint][]route.Interceptor
	Guards            []route.Guard
	Filters           []route.ExceptionFilter
	Global            gin.HandlersChain
	Routes            map[Endpoint]gin.HandlersChain
}

// BuildWithMapper captures middleware and the error policy for this engine only.
func BuildWithMapper(prefix string, routes []route.Route, mapper func(error) *route.Error, mw Middleware) (http.Handler, error) {
	if prefix != "" && !strings.HasPrefix(prefix, "/") {
		return nil, fmt.Errorf("invalid global prefix %q: expected leading slash", prefix)
	}
	engine := gin.New()
	engine.Use(recoverRequest)
	var dev *development
	if launch.Supervised() {
		dev = &development{engine: engine, log: launch.Development{Routes: map[string]string{}}}
		engine.Use(func(c *gin.Context) {
			c.Request.Pattern = c.FullPath()
			c.Next()
		})
	}
	if len(mw.Global) > 0 {
		if err := useGlobal(engine, mw.Global); err != nil {
			return nil, err
		}
	}
	defaultLimit := int64(1 << 20)
	if mw.JSONLimit != nil {
		defaultLimit = *mw.JSONLimit
		if defaultLimit <= 0 {
			return nil, errors.New("JSON body limit must be positive")
		}
	}
	limits := maps.Clone(mw.JSONLimits)
	pending := maps.Clone(mw.Routes)
	pendingInterceptors := maps.Clone(mw.RouteInterceptors)
	group := engine.Group(prefix)
	for _, r := range routes {
		method, path, ok := strings.Cut(r.Path, " ")
		if !ok {
			method, path = http.MethodGet, r.Path
		}
		switch method {
		case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete:
		default:
			return nil, fmt.Errorf("unsupported HTTP method %q", method)
		}
		if !strings.HasPrefix(path, "/") || r.NewInput == nil || r.Invoke == nil {
			return nil, fmt.Errorf("invalid %s route %q", method, path)
		}
		if len(mw.Guards) > 0 {
			r.Guards = slices.Concat(mw.Guards, r.Guards)
		}
		if len(mw.Filters) > 0 {
			r.Filters = slices.Concat(mw.Filters, r.Filters)
		}
		key := Endpoint{method, path}
		limit := defaultLimit
		if n, ok := limits[key]; ok {
			if n <= 0 {
				return nil, fmt.Errorf("register %s: JSON body limit must be positive", r.Path)
			}
			limit = n
			delete(limits, key)
		}
		chain := slices.Concat(mw.Interceptors, r.Interceptors, pendingInterceptors[key])
		delete(pendingInterceptors, key)
		if err := register(group, method, path, r, mapper, pending[key], chain, limit); err != nil {
			return nil, err
		}
		delete(pending, key)
		if dev != nil {
			dev.log.Routes[r.Path] = method + " " + group.Group(path).BasePath()
		}
	}
	if err := checkRoutes("JSON limit", limits); err != nil {
		return nil, err
	}
	if err := checkRoutes("middleware", pending); err != nil {
		return nil, err
	}
	if err := checkRoutes("interceptor", pendingInterceptors); err != nil {
		return nil, err
	}
	if dev != nil {
		return dev, nil
	}
	return engine, nil
}

func checkRoutes[T any](kind string, pending map[Endpoint]T) error {
	if len(pending) == 0 {
		return nil
	}
	var missing []string
	for key := range pending {
		missing = append(missing, key.Method+" "+key.Path)
	}
	slices.Sort(missing)
	return fmt.Errorf("unknown %s routes: %s", kind, strings.Join(missing, ", "))
}

// Build the chain once per endpoint. Only the result cache is request-local.
type execution func(context.Context, *gin.Context, []byte) (any, error)

// interceptorCall keeps the downstream arguments and cached result together.
// Like sync.OnceValues, Next replays the original panic on every call.
type interceptorCall struct {
	once      sync.Once
	completed bool
	run       execution
	ctx       context.Context
	c         *gin.Context
	body      []byte
	result    any // returned value when completed, otherwise the recovered panic
	err       error
}

func (call *interceptorCall) next() (any, error) {
	call.once.Do(func() {
		defer func() {
			call.run, call.ctx, call.c, call.body = nil, nil, nil, nil
			if !call.completed {
				call.result = recover()
				panic(call.result)
			}
		}()
		call.result, call.err = call.run(call.ctx, call.c, call.body)
		call.completed = true
	})
	if !call.completed {
		panic(call.result)
	}
	return call.result, call.err
}

func wrapInterceptor(intercept route.Interceptor, run execution) execution {
	return func(ctx context.Context, c *gin.Context, body []byte) (any, error) {
		call := &interceptorCall{run: run, ctx: ctx, c: c, body: body}
		return intercept(ctx, call.next)
	}
}

func useGlobal(engine *gin.Engine, handlers gin.HandlersChain) (err error) {
	// Gin rebuilds the 404/405 chains here and panics on excessive length.
	defer func() {
		if cause := recover(); cause != nil {
			err = fmt.Errorf("register global middleware: %v", cause)
		}
	}()
	if slices.ContainsFunc(handlers, func(h gin.HandlerFunc) bool { return h == nil }) {
		return errors.New("nil global middleware")
	}
	engine.Use(handlers...)
	return nil
}

// An interface may contain a typed nil, including a nil Catch callback.
func nilComponent(component any) bool {
	v := reflect.ValueOf(component)
	switch v.Kind() {
	case reflect.Invalid:
		return true
	case reflect.Pointer, reflect.Func, reflect.Map, reflect.Slice, reflect.Chan:
		return v.IsNil()
	}
	return false
}

func register(group *gin.RouterGroup, method, path string, r route.Route, mapper func(error) *route.Error, handlers gin.HandlersChain, chain []route.Interceptor, limit int64) (err error) {
	// Gin panics on conflicts. Discard the partially built engine on error.
	defer func() {
		if cause := recover(); cause != nil {
			err = fmt.Errorf("register %s %s: %v", method, path, cause)
		}
	}()
	if err := r.Response.Validate(); err != nil {
		return fmt.Errorf("register %s %s: %w", method, path, err)
	}
	r.Response.Headers = slices.Clone(r.Response.Headers)
	for _, guard := range r.Guards {
		if nilComponent(guard) {
			return fmt.Errorf("nil guard for %s %s", method, path)
		}
	}
	for _, pipe := range r.Pipes {
		if nilComponent(pipe) {
			return fmt.Errorf("nil pipe for %s %s", method, path)
		}
	}
	for _, filter := range r.Filters {
		if nilComponent(filter) {
			return fmt.Errorf("nil filter for %s %s", method, path)
		}
	}
	if slices.ContainsFunc(handlers, func(h gin.HandlerFunc) bool { return h == nil }) {
		return fmt.Errorf("nil middleware for %s %s", method, path)
	}
	var fields fieldPlan
	run := func(ctx context.Context, c *gin.Context, body []byte) (any, error) {
		in := r.NewInput()
		if len(body) > 0 {
			if err := fields.bindJSON(body, in); err != nil {
				return nil, &route.Error{Status: 400, Code: "INVALID_ARGUMENT"}
			}
		}
		if err := fields.bind(c, in); err != nil {
			return nil, &route.Error{Status: 400, Code: "INVALID_ARGUMENT"}
		}
		if len(r.Pipes) > 0 {
			metadata := route.ArgumentMetadata{Metatype: reflect.TypeOf(in).Elem()}
			for _, pipe := range r.Pipes {
				if err := pipe.Transform(ctx, in, metadata); err != nil {
					return nil, err
				}
			}
		}
		if err := validateInput(in); err != nil {
			return nil, &route.Error{Status: 400, Code: "INVALID_ARGUMENT"}
		}
		return r.Invoke(ctx, in)
	}
	for i := len(chain) - 1; i >= 0; i-- {
		if chain[i] == nil {
			return fmt.Errorf("nil interceptor for %s %s", method, path)
		}
		run = wrapInterceptor(chain[i], run)
	}
	endpoint := func(c *gin.Context) {
		if c.Writer.Written() {
			c.Abort()
			return
		}
		initial := r.RequestContext(c.Request, c.FullPath())
		if r.BeginScope != nil {
			scoped, release := r.BeginScope(initial)
			defer release()
			initial = scoped
		}
		ctx, out, err, panicked := execute(initial, c, limit, r.Guards, run, len(r.Filters) != 0)
		if c.Writer.Written() {
			c.Abort()
			return
		}
		if ctx == nil {
			respondError(c, nil, nil)
			return
		}
		if err != nil {
			for _, filter := range slices.Backward(r.Filters) {
				if public, ok := filter.Catch(ctx, err); ok {
					writeError(c, public)
					return
				}
			}
			if panicked {
				respondError(c, nil, nil)
				return
			}
			respondError(c, mapper, err)
			return
		}
		writeSuccess(c, r.Response, out)
	}
	group.Handle(method, path, append(slices.Clip(handlers), endpoint)...)
	return nil
}

// Short plain strings need only quotes. Bound the extra scan and leave
// escaping, invalid UTF-8 and all custom marshalers to encoding/json.
func marshalResponse(out any) ([]byte, error) {
	s, ok := out.(string)
	if !ok || len(s) > 64 {
		return json.Marshal(out)
	}
	for i := 0; i < len(s); i++ {
		b := s[i]
		if b < 0x20 || b >= 0x7f || b == '"' || b == '\\' || b == '&' || b == '<' || b == '>' {
			return json.Marshal(out)
		}
	}
	data := make([]byte, len(s)+2)
	data[0], data[len(data)-1] = '"', '"'
	copy(data[1:], s)
	return data, nil
}

func writeSuccess(c *gin.Context, v route.Response, out any) {
	status := v.Status
	if status == 0 {
		status = http.StatusOK
	}
	var data []byte
	var err error
	if v.Redirect == "" && status != http.StatusNoContent && status != http.StatusResetContent {
		data, err = marshalResponse(out)
		if err != nil {
			// A Marshaler may wrap a route.Error. It is never a business error.
			respondError(c, nil, nil)
			return
		}
	}
	if c.Writer.Written() {
		c.Abort()
		return
	}
	for _, h := range v.Headers {
		c.Header(h[0], h[1])
	}
	switch {
	case v.Redirect != "":
		c.Redirect(status, v.Redirect)
	case data == nil:
		c.Status(status)
		c.Writer.WriteHeaderNow()
	default:
		// Response.Validate restricts this branch to body-bearing 2xx.
		// Call the same Gin renderer without boxing Data as render.Render.
		c.Status(status)
		body := render.Data{ContentType: "application/json; charset=utf-8", Data: data}
		if err := body.Render(c.Writer); err != nil {
			_ = c.Error(err)
			c.Abort()
		}
	}
}

// Recover only the endpoint chain. A panic in a filter, mapper or encoder
// reaches the outer recovery directly and cannot trigger another dispatch.
func execute(initial context.Context, c *gin.Context, limit int64, guards []route.Guard, run execution, filterPanics bool) (ctx context.Context, out any, err error, panicked bool) {
	ctx = initial
	// Preserve existing middleware recovery when the route has no filters.
	if filterPanics {
		defer func() {
			if recover() != nil {
				err = route.PanicError{}
				panicked = true
			}
		}()
	}
	var parsed jsonBody
	defer parsed.release()
	if err := parsed.parse(c, limit); err != nil {
		return ctx, nil, err, false
	}
	for _, guard := range guards {
		next, failure := guard.CanActivate(ctx, c.Request.Header)
		if failure != nil {
			return ctx, nil, failure, false
		}
		if next == nil {
			return nil, nil, nil, false
		}
		ctx = next
	}
	out, err = run(ctx, c, parsed.data)
	return
}

// ReadFrom needs bytes.MinRead free even for the final EOF read. Reuse
// only fixed-size storage so an oversized request cannot grow the pool.
const smallJSON = 512

var jsonScratch = sync.Pool{New: func() any { return new([smallJSON + bytes.MinRead]byte) }}

// Keep validated JSON alive through synchronous Next calls. DTO decoding
// and custom unmarshaling belong to argument extraction, after guards.
type jsonBody struct {
	data    []byte
	scratch *[smallJSON + bytes.MinRead]byte
}

func (b *jsonBody) release() {
	if b.scratch != nil {
		clear(b.scratch[:])
		jsonScratch.Put(b.scratch)
	}
}

func (b *jsonBody) parse(c *gin.Context, limit int64) error {
	r := c.Request
	if r.Body == nil || r.Body == http.NoBody {
		return nil
	}
	// Avoid allocating a parameter map for common JSON headers. Let mime
	// handle other spellings, quoted parameters and malformed headers.
	switch contentType := r.Header.Get("Content-Type"); contentType {
	case gin.MIMEJSON, "application/json; charset=utf-8", "application/json; charset=UTF-8":
	default:
		media, params, err := mime.ParseMediaType(contentType)
		if err != nil || media != gin.MIMEJSON {
			return nil
		}
		if charset := params["charset"]; charset != "" && !strings.EqualFold(charset, "utf-8") {
			return &route.Error{Status: 415, Code: "UNSUPPORTED_MEDIA_TYPE"}
		}
	}
	reader := http.MaxBytesReader(c.Writer, c.Request.Body, limit)
	var body []byte
	var err error
	if n := c.Request.ContentLength; n > 0 && n <= smallJSON {
		// Length is only a hint. Read through EOF even if middleware
		// replaced the body, keeping the same limit and trailing-data checks.
		b.scratch = jsonScratch.Get().(*[smallJSON + bytes.MinRead]byte)
		buf := bytes.NewBuffer(b.scratch[:0])
		_, err = buf.ReadFrom(reader)
		body = buf.Bytes()
	} else {
		body, err = io.ReadAll(reader)
	}
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return &route.Error{Status: 413, Code: "BODY_TOO_LARGE"}
		}
		return &route.Error{Status: 400, Code: "INVALID_ARGUMENT"}
	}
	if len(body) == 0 {
		return nil
	}
	body = bytes.TrimLeft(body, " \t\r\n")
	if len(body) == 0 || (body[0] != '{' && body[0] != '[') || !json.Valid(body) {
		return &route.Error{Status: 400, Code: "INVALID_ARGUMENT"}
	}
	b.data = body
	return nil
}
