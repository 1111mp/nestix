package route

import (
	"context"
	"errors"
)

// Next runs the remaining interceptors, input creation, binding, validation
// and controller at most once per request. With no argument it inherits the
// current interceptor context; one argument selects a context derived from it.
// Nil contexts and more than one argument return ErrInvalidNextContext without
// consuming the execution. Repeated valid calls ignore new contexts and replay
// the result and error, or repeat the same panic. Call it synchronously and do
// not retain it after returning.
type Next func(...context.Context) (any, error)

// ErrInvalidNextContext identifies invalid Next arguments, including a context
// which does not retain the current HTTP execution identity on the first call.
var ErrInvalidNextContext = errors.New("invalid interceptor next context")

// Interceptor runs before binding with the context selected by guards or the
// preceding interceptor. Derive contexts from ctx to retain request scope,
// execution metadata and parent cancellation.
// Return without calling next to skip the rest of the chain.
// An interceptor may be shared by concurrent requests.
type Interceptor func(ctx context.Context, next Next) (any, error)

// HTTPInterceptor is the provider contract for @UseInterceptors and
// GlobalInterceptor. Implementations are shared by concurrent requests.
type HTTPInterceptor interface {
	Intercept(context.Context, Next) (any, error)
}

// Intercept also allows a provider to return an existing Interceptor.
func (f Interceptor) Intercept(ctx context.Context, next Next) (any, error) {
	return f(ctx, next)
}

// WithInterceptorNodes records generated provider indices in declaration order.
func (r Route) WithInterceptorNodes(ids ...int) Route {
	r.InterceptorNodes = ids
	return r
}
