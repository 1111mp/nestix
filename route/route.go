// Package route defines public HTTP errors and the generated handler contract.
package route

import "context"

// Error exposes only the HTTP status and a client-safe code.
type Error struct {
	Status int
	Code   string
}

func (e *Error) Error() string { return e.Code }

// Route is a GET endpoint for generated code. NewInput returns a fresh
// pointer, which the adapter populates from URI parameters before Invoke.
type Route struct {
	Path     string
	NewInput func() any
	Invoke   func(context.Context, any) (any, error)
}

// Of infers the controller's input type, including unexported DTOs.
func Of[I, O any](path string, fn func(context.Context, I) (O, error)) Route {
	return Route{
		Path:     path,
		NewInput: func() any { return new(I) },
		Invoke: func(ctx context.Context, input any) (any, error) {
			return fn(ctx, *input.(*I))
		},
	}
}
