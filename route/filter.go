package route

import (
	"context"
	"errors"
)

// ExceptionFilter handles errors escaping an HTTP endpoint. Return false to
// continue matching. Returning true owns the response, even for a nil or
// invalid result (which becomes 500 INTERNAL). Instances may run concurrently.
type ExceptionFilter interface {
	Catch(context.Context, error) (*Error, bool)
}

// PanicError represents a recovered endpoint panic without exposing its value.
type PanicError struct{}

func (PanicError) Error() string { return "endpoint panic" }

type typedFilter[T error] func(context.Context, T) *Error

func (f typedFilter[T]) Catch(ctx context.Context, err error) (*Error, bool) {
	cause, ok := errors.AsType[T](err)
	if !ok {
		return nil, false
	}
	return f(ctx, cause), true
}

// Catch matches a wrapped error using errors.AsType. Use Catch[error] for
// a catch-all. The callback must return a client-safe status and code.
func Catch[T error](fn func(context.Context, T) *Error) ExceptionFilter {
	return typedFilter[T](fn)
}

// WithFilterNodes records generated provider indices in declaration order.
func (r Route) WithFilterNodes(ids ...int) Route {
	r.FilterNodes = ids
	return r
}
