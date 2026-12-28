package route

import "context"

// Next runs the remaining interceptors, input creation, binding, validation
// and controller at most once per request. Repeated calls return the same
// result and error, or repeat the same panic. Call it synchronously and do
// not retain it after returning.
type Next func() (any, error)

// Interceptor runs before binding with the context returned by the guards.
// Return without calling next to skip the rest of the chain.
// An interceptor may be shared by concurrent requests.
type Interceptor func(ctx context.Context, next Next) (any, error)
