package route

import (
	"context"
	"net/http"
	"net/url"
	"reflect"
)

// Target identifies a controller by its non-pointer Go type and optionally an exported method.
type Target struct {
	Type   reflect.Type
	Method string
}

func controllerTarget(typ reflect.Type) Target {
	if typ != nil && typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}
	return Target{Type: typ}
}

// Controller returns the same target for T and *T.
func Controller[T any]() Target {
	return controllerTarget(reflect.TypeFor[T]())
}

// Handler selects a method. NewReflector rejects empty and unknown method names.
func (target Target) Handler(method string) Target {
	if method == "" {
		return Target{}
	}
	target.Method = method
	return target
}

// WithHandler associates a generated endpoint with its controller method.
func (endpoint Route) WithHandler(controller any, method string) Route {
	endpoint.Handler = controllerTarget(reflect.TypeOf(controller)).Handler(method)
	return endpoint
}

type executionKey struct{}

// ExecutionContext describes an HTTP endpoint after middleware has run.
type ExecutionContext struct {
	reflector *Reflector
	handler   Target
	pattern   string
	request   *requestSnapshot
	ctx       context.Context
}

// Store only the fields exposed by Request. The URL and headers must be
// copied before guards run, even when no guard ends up reading them.
type requestSnapshot struct {
	method, host, remoteAddr, requestURI, proto string
	major, minor                                int
	uri                                         url.URL
	hasURL                                      bool
	fields                                      []headerField
	values                                      []string
}

type headerField struct {
	name  string
	count int // -1 preserves nil slices, distinct from empty slices.
}

// Copy Userinfo too: a caller can overwrite the value through its pointer.
func snapshotURL(u url.URL) url.URL {
	if u.User != nil {
		user := *u.User
		u.User = &user
	}
	return u
}

// Pack values in field order so each Request needs just one slice copy
// and no map iteration over the original headers.
func (s *requestSnapshot) captureHeaders(h http.Header) {
	if h == nil {
		return
	}
	n := 0
	for _, values := range h {
		n += len(values)
	}
	s.values = make([]string, 0, n)
	s.fields = make([]headerField, 0, len(h))
	for name, values := range h {
		count := len(values)
		if values == nil {
			count = -1
		}
		s.fields = append(s.fields, headerField{name, count})
		s.values = append(s.values, values...)
	}
}

func (s *requestSnapshot) headers() http.Header {
	if s.fields == nil {
		return nil
	}
	h := make(http.Header, len(s.fields))
	values := make([]string, len(s.values))
	copy(values, s.values)
	for _, f := range s.fields {
		n := f.count
		if n < 0 {
			h[f.name] = nil
			continue
		}
		// Appending to one header must not overwrite the next header.
		h[f.name] = values[:n:n]
		values = values[n:]
	}
	return h
}

// RequestContext captures request metadata before the first guard runs.
func (endpoint Route) RequestContext(request *http.Request, pattern string) context.Context {
	s := &requestSnapshot{
		method: request.Method, host: request.Host, remoteAddr: request.RemoteAddr, requestURI: request.RequestURI,
		proto: request.Proto, major: request.ProtoMajor, minor: request.ProtoMinor,
		hasURL: request.URL != nil,
	}
	if s.hasURL {
		s.uri = snapshotURL(*request.URL)
	}
	s.captureHeaders(request.Header)
	execution := ExecutionContext{reflector: endpoint.reflector, handler: endpoint.Handler, pattern: pattern, request: s}
	return context.WithValue(request.Context(), executionKey{}, execution)
}

// ExecutionFrom also succeeds for legacy routes. Check HasHandler before authorization.
func ExecutionFrom(ctx context.Context) (ExecutionContext, bool) {
	execution, found := ctx.Value(executionKey{}).(ExecutionContext)
	if found {
		execution.ctx = ctx
	}
	return execution, found
}

// HasHandler reports whether the route supplied a controller and method.
func (execution ExecutionContext) HasHandler() bool {
	return execution.handler.Type != nil && execution.handler.Method != ""
}

func (execution ExecutionContext) Type() string { return "http" }

func (execution ExecutionContext) Controller() Target {
	return Target{Type: execution.handler.Type}
}

func (execution ExecutionContext) Handler() Target { return execution.handler }

func (execution ExecutionContext) Pattern() string { return execution.pattern }

// Request returns an independent snapshot with the caller's context, no body
// and no access to the response writer.
func (execution ExecutionContext) Request() *http.Request {
	s := execution.request
	r := http.Request{
		Method: s.method, Host: s.host, RemoteAddr: s.remoteAddr, RequestURI: s.requestURI,
		Proto: s.proto, ProtoMajor: s.major, ProtoMinor: s.minor,
		Pattern: execution.pattern, Body: http.NoBody, Header: s.headers(),
	}
	if s.hasURL {
		u := snapshotURL(s.uri)
		r.URL = &u
	}
	return r.WithContext(execution.ctx)
}

// WithReflector attaches generated controller and handler metadata at startup.
func (endpoint Route) WithReflector(r *Reflector) Route {
	endpoint.reflector = r
	return endpoint
}

// Reflector returns the application metadata, or nil without generated decorators.
func (execution ExecutionContext) Reflector() *Reflector { return execution.reflector }
