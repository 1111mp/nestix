// Package gin binds generated HTTP endpoints without exposing Gin to controllers.
package gin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"log/slog"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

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
	RequestTimeout    time.Duration
	RouteTimeouts     map[Endpoint]time.Duration
	ErrorLogger       *slog.Logger
	BodyLimit         int64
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
	if mw.BodyLimit < 0 {
		return nil, errors.New("body limit must not be negative")
	}
	if mw.BodyLimit == 0 {
		mw.BodyLimit = 1 << 20
	}
	if mw.RequestTimeout < 0 {
		return nil, errors.New("request timeout must not be negative")
	}
	for _, timeout := range mw.RouteTimeouts {
		if timeout < 0 {
			return nil, errors.New("request timeout must not be negative")
		}
	}
	hasMiddleware := len(mw.Global) > 0
	if !hasMiddleware {
		for _, chain := range mw.Routes {
			if len(chain) > 0 {
				hasMiddleware = true
				break
			}
		}
	}
	var outerFilters []route.ExceptionFilter
	skippedFilters := 0
	for _, filter := range mw.Filters {
		if nilComponent(filter) {
			return nil, errors.New("nil global filter")
		}
		if scoped, ok := filter.(interface{ NeedsEndpointScope() bool }); ok && scoped.NeedsEndpointScope() {
			skippedFilters++
			continue
		}
		outerFilters = append(outerFilters, filter)
	}
	engine := gin.New()
	validator := new(inputValidator)
	if hasMiddleware && len(outerFilters) > 0 {
		engine.Use(recoverMiddlewareWithFilters(outerFilters, mw.ErrorLogger))
	} else {
		engine.Use(recoverRequestWithLogger(mw.ErrorLogger))
	}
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
	engine.NoRoute(notFoundHandler(outerFilters, mw.ErrorLogger))
	pending := maps.Clone(mw.Routes)
	pendingInterceptors := maps.Clone(mw.RouteInterceptors)
	pendingTimeouts := maps.Clone(mw.RouteTimeouts)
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
		chain := slices.Concat(mw.Interceptors, r.Interceptors, pendingInterceptors[key])
		delete(pendingInterceptors, key)
		timeout := mw.RequestTimeout
		if override, ok := pendingTimeouts[key]; ok {
			timeout = override
		}
		delete(pendingTimeouts, key)
		if err := register(group, method, path, r, mapper, pending[key], chain, validator, mw.BodyLimit, hasMiddleware && len(outerFilters) > 0, mw.ErrorLogger, timeout); err != nil {
			return nil, err
		}
		delete(pending, key)
		if dev != nil {
			dev.log.Routes[r.Path] = method + " " + group.Group(path).BasePath()
		}
	}
	if err := checkRoutes("middleware", pending); err != nil {
		return nil, err
	}
	if err := checkRoutes("interceptor", pendingInterceptors); err != nil {
		return nil, err
	}
	if err := checkRoutes("request timeout", pendingTimeouts); err != nil {
		return nil, err
	}
	if skippedFilters > 0 {
		log.Printf("nestix: %d request-scoped global filter(s) do not handle middleware panics or unknown routes; register an ordinary global filter for these failures", skippedFilters)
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
type execution func(context.Context, *gin.Context) (any, error)

// Diagnostic context is request-local and only allocated for filtered chains.
// It records the most recently entered downstream context.
type executionStateKey struct{}
type executionState struct {
	context.Context
	ctx context.Context
}

func (s *executionState) Value(key any) any {
	if _, ok := key.(executionStateKey); ok {
		return s
	}
	return s.Context.Value(key)
}
func (*executionState) String() string     { return "nestix.interceptorContext" }
func (s *executionState) GoString() string { return s.String() }
func rememberExecution(ctx, selected context.Context) {
	if state, ok := ctx.Value(executionStateKey{}).(*executionState); ok {
		state.ctx = selected
	}
}

// interceptorCall keeps the downstream arguments and cached result together.
// Like sync.OnceValues, Next replays the original panic on every call.
type interceptorCall struct {
	once         sync.Once
	completed    bool
	trackContext bool
	run          execution
	ctx          context.Context
	c            *gin.Context
	result       any // returned value when completed, otherwise the recovered panic
	err          error
}

func (call *interceptorCall) next(contexts ...context.Context) (any, error) {
	if len(contexts) > 1 {
		return nil, fmt.Errorf("%w: expected zero or one argument", route.ErrInvalidNextContext)
	}
	if len(contexts) == 1 {
		if nilComponent(contexts[0]) {
			return nil, fmt.Errorf("%w: nil context", route.ErrInvalidNextContext)
		}
		// Once execution completed, its context is released and new contexts have
		// no effect. Before execution, reject an unrelated request identity.
		if call.ctx != nil {
			original, ok := route.ExecutionFrom(call.ctx)
			selected, valid := route.ExecutionFrom(contexts[0])
			if ok && (!valid || selected.Request() != original.Request()) {
				return nil, fmt.Errorf("%w: context must retain the current request", route.ErrInvalidNextContext)
			}
		}
	}

	call.once.Do(func() {
		defer func() {
			// A successful downstream call returns to this layer's context;
			// a propagated failure keeps the deepest entered context.
			if call.completed && call.err == nil && call.trackContext {
				rememberExecution(call.ctx, call.ctx)
			}
			call.run, call.ctx, call.c = nil, nil, nil
			if !call.completed {
				call.result = recover()
				panic(call.result)
			}
		}()
		selected := call.ctx
		if len(contexts) == 1 {
			selected = contexts[0]
		}
		call.result, call.err = call.run(selected, call.c)
		call.completed = true
	})
	if !call.completed {
		panic(call.result)
	}
	return call.result, call.err
}

func wrapInterceptor(intercept route.Interceptor, run execution, trackContext bool) execution {
	return func(ctx context.Context, c *gin.Context) (any, error) {
		if trackContext {
			rememberExecution(ctx, ctx)
		}
		call := &interceptorCall{run: run, ctx: ctx, c: c, trackContext: trackContext}
		out, err := intercept(ctx, call.next)
		if err == nil && trackContext {
			rememberExecution(ctx, ctx)
		}
		return out, err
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

func register(group *gin.RouterGroup, method, path string, r route.Route, mapper func(error) *route.Error, handlers gin.HandlersChain, chain []route.Interceptor, validator *inputValidator, bodyLimit int64, protectMiddleware bool, logger *slog.Logger, timeout time.Duration) (err error) {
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
	trackContext := len(r.Filters) > 0 && len(chain) > 0
	run := func(ctx context.Context, c *gin.Context) (any, error) {
		if trackContext {
			rememberExecution(ctx, ctx)
		}
		in := r.NewInput()
		fields.prepare(reflect.TypeOf(in).Elem())
		if err := fields.bindBody(c, in, bodyLimit); err != nil {
			return nil, err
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
		if err := validator.validate(in, fields.hasValidation); err != nil {
			return nil, err
		}
		return r.Invoke(ctx, in)
	}
	for i := len(chain) - 1; i >= 0; i-- {
		if chain[i] == nil {
			return fmt.Errorf("nil interceptor for %s %s", method, path)
		}
		run = wrapInterceptor(chain[i], run, trackContext)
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
		ctx, out, err, panicked := execute(initial, c, r.Guards, run, len(r.Filters) != 0, len(chain) != 0, logger)
		if trackContext && ctx != nil {
			if state, ok := ctx.Value(executionStateKey{}).(*executionState); ok {
				// A retained component context must not keep a deeper transaction
				// or span alive through this diagnostic reference after dispatch.
				defer func() { state.ctx = nil }()
			}
		}
		if c.Writer.Written() {
			if err != nil && !panicked {
				logFailure(logger, c, "endpoint", err, false)
			}
			c.Abort()
			return
		}
		if ctx == nil {
			respondError(c, nil, nil, logger)
			return
		}
		if err != nil {
			dispatchEndpointError(ctx, c, r.Filters, mapper, err, panicked, logger)
			return
		}
		if encodingErr := writeSuccess(c, r.Response, out, logger); encodingErr != nil {
			if c.Writer.Written() {
				c.Abort()
				return
			}
			resetResponseContentHeaders(c)
			dispatchEndpointError(ctx, c, r.Filters, nil, encodingErr, true, logger)
		}
	}
	if timeout > 0 {
		endpoint = requestTimeoutEndpoint(r, chain, mapper, validator, bodyLimit, logger, timeout)
	}
	if protectMiddleware {
		body := endpoint
		endpoint = func(c *gin.Context) { defer recoverEndpointBoundary(c, logger); body(c) }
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

func writeSuccess(c *gin.Context, v route.Response, out any, logger *slog.Logger) error {
	status := v.Status
	if status == 0 {
		status = http.StatusOK
	}
	var data []byte
	var err error
	if v.Redirect == "" && status != http.StatusNoContent && status != http.StatusResetContent {
		data, err = encodeResponse(out, c, logger)
		if err != nil {
			return err
		}
	}
	if c.Writer.Written() {
		c.Abort()
		return nil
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
			logFailure(logger, c, "write", err, false)
		}
	}
	return nil
}

// Recover endpoint execution separately from response encoding. A panic in a
// filter or mapper reaches outer recovery and cannot trigger another dispatch.
func execute(initial context.Context, c *gin.Context, guards []route.Guard, run execution, filterPanics, trackContext bool, logger *slog.Logger) (ctx context.Context, out any, err error, panicked bool) {
	ctx = initial
	// Preserve existing middleware recovery when the route has no filters.
	if filterPanics {
		defer func() {
			if cause := recover(); cause != nil {
				logFailure(logger, c, "endpoint", cause, true)
				err = route.PanicError{}
				panicked = true
			}
		}()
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
	if filterPanics && trackContext {
		state := &executionState{Context: ctx, ctx: ctx}
		ctx = state
		defer func() { ctx = state.ctx }()
	}
	out, err = run(ctx, c)
	return
}

// ReadFrom needs bytes.MinRead free even for the final EOF read. Reuse
// only fixed-size storage so an oversized request cannot grow the pool.
const smallJSON = 512

var jsonScratch = sync.Pool{New: func() any { return new([smallJSON + bytes.MinRead]byte) }}

// Bind the body before URI parameters so validation runs once on the
// complete DTO and the URL takes precedence over any JSON field.
func bindJSON(c *gin.Context, in any) error { return bindJSONWithLimit(c, in, 1<<20) }

func bindJSONWithLimit(c *gin.Context, in any, limit int64) error {
	if c.Request.Body == nil || c.Request.Body == http.NoBody {
		return &route.Error{Status: 400, Code: "INVALID_ARGUMENT"}
	}
	if c.ContentType() != gin.MIMEJSON {
		return &route.Error{Status: 415, Code: "UNSUPPORTED_MEDIA_TYPE"}
	}
	reader := http.MaxBytesReader(c.Writer, c.Request.Body, limit)
	var body []byte
	var err error
	if n := c.Request.ContentLength; n > 0 && n <= smallJSON {
		// Length is only a hint. Read through EOF even if middleware
		// replaced the body, keeping the same limit and trailing-data checks.
		scratch := jsonScratch.Get().(*[smallJSON + bytes.MinRead]byte)
		defer func() {
			clear(scratch[:])
			jsonScratch.Put(scratch)
		}()
		buf := bytes.NewBuffer(scratch[:0])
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
	body = bytes.TrimSpace(body)
	if len(body) == 0 || body[0] != '{' || json.Unmarshal(body, in) != nil {
		return &route.Error{Status: 400, Code: "INVALID_ARGUMENT"}
	}
	return nil
}
