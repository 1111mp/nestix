// Package route defines the prototype's generated registration contract.
package route

import "context"

type Route struct {
	Method, Path    string
	Status          int
	Source, Handler string
	NewInput        func() any
	Invoke          func(context.Context, any) (any, error)
}

// Of binds the method at compile time. Invoke takes the pointer from NewInput.
func Of[I, O any](method, path string, status int, source, handler string, fn func(context.Context, I) (O, error)) Route {
	return Route{method, path, status, source, handler, func() any { return new(I) }, func(ctx context.Context, input any) (any, error) {
		return fn(ctx, *input.(*I))
	}}
}
