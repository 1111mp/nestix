// Replaces controller.go in a disposable copy of example 02.
package main

import (
	"context"
	"fmt"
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

// @GET /:id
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
		mark(ctx, "mw")
		defer func() { fmt.Println("TRACE", mark(ctx, "/mw").events) }()
		c.Next()
	})
	app.UseFor("GET", path, func(c *gin.Context) {
		ctx := c.Request.Context()
		mark(ctx, "route")
		defer mark(ctx, "/route")
		c.Next()
	})
	app.UseGuards(guard("guard"))
	app.UseInterceptors(func(ctx context.Context, next route.Next) (any, error) {
		t := mark(ctx, "outer")
		defer mark(ctx, "/outer")
		if t.mode == "cancel" && ctx.Err() != context.Canceled {
			panic("lost cancellation")
		}
		v, err := next()
		if err != nil {
			return nil, err
		}
		return []any{v}, nil
	})
	app.UseInterceptorsFor("GET", path, func(ctx context.Context, next route.Next) (any, error) {
		t := mark(ctx, "inner")
		defer mark(ctx, "/inner")
		if t.mode == "short" {
			return "cached", nil
		}
		v, err := next()
		if t.mode == "panic" {
			panic("secret")
		}
		if again, e := next(); again != v || e != err {
			panic("inconsistent next")
		}
		return v, err
	})
}
