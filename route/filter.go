package route

import (
	"context"
	"errors"
)

// ExceptionFilter handles HTTP errors within its registration boundary. Return false to
// continue matching. Returning true owns the response, even for a nil or
// invalid result (which becomes 500 INTERNAL). Instances may run concurrently.
type ExceptionFilter interface {
	Catch(context.Context, error) (*Error, bool)
}

// PanicError represents a recovered request panic without exposing its value.
type PanicError struct{}

func (PanicError) Error() string { return "request panic" }

// NotFoundError identifies a request that did not match an endpoint.
// It carries no raw URL or query; inspect the request context when needed.
type NotFoundError struct{}

func (NotFoundError) Error() string { return "route not found" }

// ResponseEncodingError identifies a failure preparing a successful JSON
// response. Cause is for explicit trusted diagnostics; it is deliberately not
// exposed through Unwrap, so embedded business errors cannot match by accident.
// An encoder panic uses PanicError as Cause without exposing its panic value.
type ResponseEncodingError struct{ Cause error }

func (*ResponseEncodingError) Error() string { return "response encoding failed" }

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
