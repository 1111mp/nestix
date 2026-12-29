package orders

import (
	"context"
	"errors"
	"sync/atomic"

	app "github.com/1111mp/nestix"
	"github.com/1111mp/nestix/route"
)

var Calls atomic.Int32

type Input struct{}
type Short struct{}

func (*Short) Intercept(context.Context, route.Next) (any, error) { return "cached", nil }

type Filter struct{}

func (*Filter) Catch(_ context.Context, err error) (*route.Error, bool) {
	if _, ok := errors.AsType[route.PanicError](err); ok {
		return &route.Error{Status: 500, Code: "PANIC"}, true
	}
	return &route.Error{Status: 422, Code: "FAILED"}, true
}

// @Controller /r
// @UseFilters Filter
type Controller struct{}

// @POST /old
func (*Controller) Old(context.Context, Input) (string, error) { Calls.Add(1); return "old", nil }

// @POST /created
// @HttpCode 201
// @Header X-Result created
// @Header Cache-Control private, no-store
func (*Controller) Create(context.Context, Input) (string, error) {
	Calls.Add(1)
	return "created", nil
}

// @GET /empty
// @HttpCode 204
// @Header X-Result empty
func (*Controller) Empty(context.Context, Input) (any, error) {
	Calls.Add(1)
	return make(chan int), nil
}

// @GET /reset
// @HttpCode 205
// @Header X-Result reset
func (*Controller) Reset(context.Context, Input) (any, error) {
	Calls.Add(1)
	return make(chan int), nil
}

// @GET /go
// @Redirect /r/new?q=1
// @Header X-Result moved
func (*Controller) Go(context.Context, Input) (any, error) { Calls.Add(1); return make(chan int), nil }

// @POST /move
// @Redirect /r/new 307
func (*Controller) Move(context.Context, Input) (string, error) { Calls.Add(1); return "unused", nil }

// @GET /short
// @UseInterceptors Short
// @HttpCode 202
// @Header X-Result short
func (*Controller) Cache(context.Context, Input) (string, error) {
	Calls.Add(1)
	return "unexpected", nil
}

// @GET /fail
// @Redirect /r/new
// @Header X-Result invalid
func (*Controller) Fail(context.Context, Input) (string, error) {
	Calls.Add(1)
	return "", errors.New("private")
}

// @GET /panic
// @HttpCode 204
// @Header X-Result invalid
func (*Controller) Panic(context.Context, Input) (string, error) { Calls.Add(1); panic("private") }

// @GET /encode
// @Header Cache-Control public
// @HttpCode 201
// @Header X-Result invalid
func (*Controller) Encode(context.Context, Input) (any, error) {
	Calls.Add(1)
	return make(chan int), nil
}

var Module = app.Module{Controllers: []any{Controller{}}}
