// Package route defines public HTTP errors and the generated handler contract.
package route

import (
	"context"
	"reflect"
)

// Error exposes only the HTTP status and a client-safe code.
type Error struct {
	Status int
	Code   string
}

func (e *Error) Error() string { return e.Code }

// Route describes a generated endpoint. Path is either a plain GET path
// or a method and path separated by a space (for example "PUT /items/:id").
// NewInput returns a fresh DTO pointer for each request.
type Route struct {
	// BeginScope is installed by generated request-scoped graphs only.
	BeginScope       func(context.Context) (context.Context, func())
	Response         Response
	inputType        reflect.Type
	metadata         *endpointMetadata
	Handler          Target
	PipeNodes        []int
	Pipes            []PipeTransform
	InterceptorNodes []int
	Interceptors     []Interceptor
	FilterNodes      []int
	Filters          []ExceptionFilter
	GuardNodes       []int
	Guards           []Guard
	Path             string
	NewInput         func() any
	Invoke           func(context.Context, any) (any, error)
}

// InputType returns the DTO type recorded by Of or Method, or nil for
// raw routes. Registration must not call the per-request NewInput factory.
func (r Route) InputType() reflect.Type { return r.inputType }

// Of infers the controller's input type, including unexported DTOs.
func Of[I, O any](path string, fn func(context.Context, I) (O, error)) Route {
	return Route{
		Path:      path,
		inputType: reflect.TypeFor[I](),
		NewInput:  func() any { return new(I) },
		Invoke: func(ctx context.Context, input any) (any, error) {
			return fn(ctx, *input.(*I))
		},
	}
}

// Method binds a generated method expression without requiring a separate
// compiler-generated method value wrapper for every endpoint.
func Method[C, I, O any](path, name string, controller C, fn func(C, context.Context, I) (O, error)) Route {
	handler := Controller[C]().Handler(name)
	return Route{
		Path:      path,
		inputType: reflect.TypeFor[I](),
		Handler:   handler,
		metadata:  &endpointMetadata{handler: handler},
		NewInput:  func() any { return new(I) },
		Invoke: func(ctx context.Context, input any) (any, error) {
			return fn(controller, ctx, *input.(*I))
		},
	}
}
