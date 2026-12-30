package main

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/1111mp/nestix"
	"github.com/1111mp/nestix/route"
)

var AppModule = nestix.Module{
	Providers:   []any{NewShared, nestix.RequestScoped(NewLocal), nestix.Transient(NewToken)},
	Controllers: []any{Basic{}, Singleton{}, Request{}, Transient{}, Order{}},
}

func main() {
	if err := nestix.New(AppModule).Listen(":8080"); err != nil {
		panic(err)
	}
}

// Only the sequential contract test installs an observer.
var observe func(string, any)

func mark(stage string, v any) {
	if observe != nil {
		observe(stage, v)
	}
}

type Shared struct{ Value string }
type Local struct{ Value string }
type Token struct{ Value string }

func NewShared() *Shared { return &Shared{"ok"} }
func NewLocal() *Local   { return &Local{"ok"} }
func NewToken() *Token   { return &Token{"ok"} }

type Auth struct{}

func (*Auth) CanActivate(ctx context.Context, h http.Header) (context.Context, error) {
	mark("G", nil)
	if h.Get("Authorization") != "Bearer demo" {
		return nil, &route.Error{Status: 403, Code: "DENIED"}
	}
	return ctx, nil
}

type Around struct{}

func (*Around) Intercept(_ context.Context, next route.Next) (any, error) {
	mark("I", nil)
	out, err := next()
	mark("i", nil)
	return out, err
}

type Normalize struct{}

func (*Normalize) Transform(_ context.Context, v any, _ route.ArgumentMetadata) error {
	mark("P", nil)
	if b, ok := v.(*Body); ok {
		b.Item = strings.TrimSpace(b.Item)
	}
	return nil
}

type MapError struct{}

var conflict = errors.New("conflict")

func (*MapError) Catch(_ context.Context, err error) (*route.Error, bool) {
	mark("F", nil)
	if err == conflict {
		return &route.Error{Status: 409, Code: "CONFLICT"}, true
	}
	return nil, false
}

type Body struct {
	Item string `json:"item" binding:"required"`
}

// @Controller /bench
type Basic struct{}

// @GET /base
func (*Basic) Base(context.Context, struct{}) (string, error) { mark("H", nil); return "ok", nil }

// @GET /guard
// @UseGuards Auth
func (b *Basic) Guard(ctx context.Context, in struct{}) (string, error) { return b.Base(ctx, in) }

// @GET /pipe
// @UsePipes Normalize
func (b *Basic) Pipe(ctx context.Context, in struct{}) (string, error) { return b.Base(ctx, in) }

// @GET /around
// @UseInterceptors Around
func (b *Basic) Around(ctx context.Context, in struct{}) (string, error) { return b.Base(ctx, in) }

// @GET /filter
// @UseFilters MapError
func (b *Basic) Filter(ctx context.Context, in struct{}) (string, error) { return b.Base(ctx, in) }

// @GET /error
// @UseFilters MapError
func (*Basic) Error(context.Context, struct{}) (string, error) { mark("H", nil); return "", conflict }

// @POST /body
// @HttpCode 200
func (*Basic) Body(_ context.Context, in Body) (string, error) { mark("H", nil); return in.Item, nil }

// @Controller /bench
type Singleton struct {
	S *Shared `inject:""`
}

// @GET /singleton
func (c *Singleton) Get(context.Context, struct{}) (string, error) {
	mark("H", c.S)
	return c.S.Value, nil
}

// @Controller /bench
type Request struct {
	S *Local `inject:""`
}

// @GET /request
func (c *Request) Get(context.Context, struct{}) (string, error) {
	mark("H", c.S)
	return c.S.Value, nil
}

// @Controller /bench
type Transient struct {
	S *Token `inject:""`
}

// @GET /transient
func (c *Transient) Get(context.Context, struct{}) (string, error) {
	mark("H", c.S)
	return c.S.Value, nil
}

// @Controller /bench
type Order struct {
	Shared *Shared `inject:""`
	Local  *Local  `inject:""`
	Token  *Token  `inject:""`
}

// @POST /order
// @HttpCode 200
// @UseGuards Auth
// @UseInterceptors Around
// @UsePipes Normalize
// @UseFilters MapError
func (c *Order) Create(_ context.Context, in Body) (string, error) {
	mark("H", c)
	if in.Item == "duplicate" {
		return "", conflict
	}
	if c.Shared.Value != in.Item || c.Token.Value != in.Item {
		return "", errors.New("invalid item")
	}
	return c.Local.Value, nil
}
