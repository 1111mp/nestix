// Replaces controller.go in a disposable copy of example 02.
package main

import (
	"context"
	"fmt"
	"io"
	"net/http"

	"github.com/1111mp/nestix"
	"github.com/1111mp/nestix/route"
	"github.com/gin-gonic/gin"
)

type traceKey struct{}
type trace struct {
	mode   string
	events []string
}

func mark(ctx context.Context, event string) *trace {
	t := ctx.Value(traceKey{}).(*trace)
	t.events = append(t.events, event)
	return t
}

type tracedBody struct {
	io.ReadCloser
	ctx     context.Context
	started bool
}

func (b *tracedBody) Read(p []byte) (int, error) {
	if !b.started {
		mark(b.ctx, "read")
		b.started = true
	}
	return b.ReadCloser.Read(p)
}

func First() guard  { return "first" }
func Second() guard { return "second" }

type guard string

func (g guard) CanActivate(ctx context.Context, _ http.Header) (context.Context, error) {
	t := mark(ctx, string(g))
	if t.mode == "deny" {
		return nil, &route.Error{Status: 403, Code: "DENIED"}
	}
	return ctx, nil
}

type ControllerGuard struct{}

func (*ControllerGuard) CanActivate(ctx context.Context, h http.Header) (context.Context, error) {
	return guard("controllerGuard").CanActivate(ctx, h)
}

type MethodGuard struct{}

func (*MethodGuard) CanActivate(ctx context.Context, h http.Header) (context.Context, error) {
	return guard("methodGuard").CanActivate(ctx, h)
}

// @Controller /hello
// @UseGuards ControllerGuard
type Controller struct{}

type input struct {
	ID int `uri:"id" binding:"required"`
}

// @POST /:id
// @UseGuards MethodGuard
func (*Controller) Hello(ctx context.Context, in input) (int, error) {
	t := mark(ctx, "invoke")
	switch t.mode {
	case "error":
		return 0, &route.Error{Status: 409, Code: "CONFLICT"}
	case "cancel":
		if ctx.Err() != context.Canceled {
			panic("lost cancellation")
		}
	}
	return in.ID, nil
}

func configure(app *nestix.App) {
	const path = "/hello/:id"
	app.Use(func(c *gin.Context) {
		t := &trace{mode: c.GetHeader("Mode")}
		ctx := context.WithValue(c.Request.Context(), traceKey{}, t)
		if t.mode == "cancel" {
			var cancel context.CancelFunc
			ctx, cancel = context.WithCancel(ctx)
			cancel()
		}
		c.Request = c.Request.WithContext(ctx)
		c.Request.Body = &tracedBody{ReadCloser: c.Request.Body, ctx: ctx}
		mark(ctx, "mw")
		defer func() { fmt.Println("TRACE", mark(ctx, "/mw").events) }()
		c.Next()
	})
	app.UseFor("POST", path, func(c *gin.Context) {
		ctx := c.Request.Context()
		mark(ctx, "route")
		defer mark(ctx, "/route")
		c.Next()
	})
	app.UseGlobalGuards(guard("guard"))
	app.UseGuards(guard("legacy"))
	app.UseInterceptors(func(ctx context.Context, next route.Next) (any, error) {
		t := mark(ctx, "outer")
		defer mark(ctx, "/outer")
		if t.mode == "cancel" && ctx.Err() != context.Canceled {
			panic("lost cancellation")
		}
		v, err := next()
		if err != nil {
			mark(ctx, "outer:"+err.Error())
			if t.mode == "convert" && err.Error() == "INVALID_ARGUMENT" {
				return nil, &route.Error{Status: 422, Code: "BAD_INPUT"}
			}
			return nil, err
		}
		return []any{v}, nil
	})
	app.UseInterceptorsFor("POST", path, func(ctx context.Context, next route.Next) (any, error) {
		t := mark(ctx, "inner")
		defer mark(ctx, "/inner")
		if t.mode == "short" {
			return "cached", nil
		}
		v, err := next()
		if err != nil {
			mark(ctx, "inner:"+err.Error())
		}
		if t.mode == "panic" {
			panic("secret")
		}
		if again, e := next(); again != v || e != err {
			panic("inconsistent next")
		}
		return v, err
	})
}
