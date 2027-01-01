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
	return endpoint.WithReflector(endpoint.routeReflector())
}

type executionKey struct{}

// ExecutionContext describes an HTTP endpoint after middleware has run.
type ExecutionContext struct {
	reflector *Reflector
	handler   Target
	pattern   string
	request   *http.Request
}

type parentContext interface{ context.Context }

// Generated routes share immutable metadata across requests. Handler is
// public, so a copied route may have been edited after construction.
type endpointMetadata struct {
	handler   Target
	reflector *Reflector
}

func (endpoint *Route) routeReflector() *Reflector {
	if endpoint.metadata == nil {
		return nil
	}
	return endpoint.metadata.reflector
}

func (endpoint *Route) executionMetadata() *endpointMetadata {
	if endpoint.metadata != nil && endpoint.metadata.handler == endpoint.Handler {
		return endpoint.metadata
	}
	if endpoint.metadata == nil && endpoint.Handler == (Target{}) {
		return &legacyMetadata
	}
	return &endpointMetadata{handler: endpoint.Handler, reflector: endpoint.routeReflector()}
}

var legacyMetadata endpointMetadata

// requestContext attaches execution metadata without copying the HTTP request.
// It embeds the parent so deadlines, cancellation and values keep their semantics.
type requestContext struct {
	parentContext
	metadata *endpointMetadata
	pattern  string
	request  *http.Request
}

func (c *requestContext) Value(key any) any {
	if _, ok := key.(executionKey); ok {
		return c
	}
	return c.parentContext.Value(key)
}

// Do not expose request headers when formatting a context.
func (*requestContext) String() string     { return "route.RequestContext" }
func (c *requestContext) GoString() string { return c.String() }

// RequestContext attaches the current HTTP request and endpoint metadata before
// guards run. The request is shared; its context is not replaced by this wrapper.
func (endpoint Route) RequestContext(request *http.Request, pattern string) context.Context {
	request.Pattern = pattern
	return &requestContext{
		parentContext: request.Context(),
		metadata:      endpoint.executionMetadata(),
		pattern:       pattern,
		request:       request,
	}
}

// ExecutionFrom also succeeds for legacy routes. Check HasHandler before authorization.
func ExecutionFrom(ctx context.Context) (ExecutionContext, bool) {
	s, ok := ctx.Value(executionKey{}).(*requestContext)
	if !ok {
		return ExecutionContext{}, false
	}
	return ExecutionContext{reflector: s.metadata.reflector, handler: s.metadata.handler, pattern: s.pattern, request: s.request}, true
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

// Request returns the original, shared HTTP request without allocating a copy.
// Header, URL and body mutations are visible to binding and other components.
// Use the component's ctx for guard/interceptor-derived values and cancellation; the request
// retains its own context. Do not read or mutate shared request data concurrently
// without synchronization, or use the body after the request has completed.
func (execution ExecutionContext) Request() *http.Request { return execution.request }

// WithReflector attaches generated controller and handler metadata at startup.
func (endpoint Route) WithReflector(r *Reflector) Route {
	endpoint.metadata = &endpointMetadata{handler: endpoint.Handler, reflector: r}
	return endpoint
}

// Reflector returns the application metadata, or nil without generated decorators.
func (execution ExecutionContext) Reflector() *Reflector { return execution.reflector }
