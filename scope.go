package nestix

import (
	"context"

	"github.com/1111mp/nestix/route"
)

// RequestScoped marks a provider or controller for lazy construction once per
// HTTP request. Its factory may take context.Context as its first argument.
func RequestScoped(provider any) any { return provider }

// Transient marks a provider for one instance per consuming instance.
// Injecting it alone does not change the lifetime of its consumer.
func Transient(provider any) any { return provider }

// ResolveV1 resolves a generated controller against the current request.
type ResolveV1 = func(context.Context) (any, error)

// ScopedMethodV1 is reserved for generated request-scoped controllers.
func ScopedMethodV1[C, I, O any](path string, resolve ResolveV1, method func(C, context.Context, I) (O, error)) route.Route {
	return route.Of(path, func(ctx context.Context, in I) (O, error) {
		v, err := resolve(ctx)
		if err != nil {
			var zero O
			return zero, err
		}
		return method(v.(C), ctx, in)
	})
}
