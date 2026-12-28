package route

import (
	"context"
	"net/http"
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
	request   *http.Request
	ctx       context.Context
}

// RequestContext captures request metadata before the first guard runs.
func (endpoint Route) RequestContext(request *http.Request, pattern string) context.Context {
	view := http.Request{
		Method: request.Method, URL: request.URL, Header: request.Header,
		Host: request.Host, RemoteAddr: request.RemoteAddr, RequestURI: request.RequestURI,
		Proto: request.Proto, ProtoMajor: request.ProtoMajor, ProtoMinor: request.ProtoMinor,
		Pattern: pattern, Body: http.NoBody,
	}
	execution := ExecutionContext{reflector: endpoint.reflector, handler: endpoint.Handler, pattern: pattern, request: view.Clone(context.Background())}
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
	return execution.request.Clone(execution.ctx)
}

// WithReflector attaches generated controller and handler metadata at startup.
func (endpoint Route) WithReflector(r *Reflector) Route {
	endpoint.reflector = r
	return endpoint
}

// Reflector returns the application metadata, or nil without generated decorators.
func (execution ExecutionContext) Reflector() *Reflector { return execution.reflector }
