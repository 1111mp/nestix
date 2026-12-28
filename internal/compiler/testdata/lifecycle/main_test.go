package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http/httptest"
	"strings"
	"testing"

	app "github.com/1111mp/nestix"
	"github.com/1111mp/nestix/route"
	"github.com/gin-gonic/gin"
	"shop.test/store/orders"
)

type globalFilter struct{}

func (globalFilter) Catch(_ context.Context, err error) (*route.Error, bool) {
	orders.Record("global")
	if _, ok := errors.AsType[route.PanicError](err); ok {
		return &route.Error{Status: 500, Code: "RECOVERED"}, true
	}
	if err != orders.Failure && errors.Is(err, orders.Failure) {
		return &route.Error{Status: 422, Code: "WRAPPED"}, true
	}
	return nil, false
}

func TestLifecycle(t *testing.T) {
	a := app.New(Root)
	a.Use(func(c *gin.Context) {
		orders.Record("middleware")
		switch c.GetHeader("Scenario") {
		case "middleware-panic":
			panic("private")
		case "written":
			c.String(202, "sent") // Deliberately continue without Abort.
		}
		c.Next()
		orders.Record("end")
	})
	a.UseInterceptors(func(ctx context.Context, next route.Next) (any, error) {
		orders.Record("outer")
		out, err := next()
		orders.Record("outer-out")
		if errors.Is(err, orders.Failure) {
			switch ctx.Value(orders.Key{}) {
			case "catch":
				return "handled", nil
			case "rethrow":
				return nil, fmt.Errorf("wrapped: %w", err)
			}
		}
		return out, err
	})
	a.UseInterceptorsFor("POST", "/orders/create", func(ctx context.Context, next route.Next) (any, error) {
		orders.Record("inner")
		out, err := next()
		if err != nil {
			orders.Record("inner-error")
		} else {
			orders.Record("inner-out")
		}
		return out, err
	})
	a.UseGlobalFilters(globalFilter{})
	a.SetErrorMapper(func(err error) *route.Error {
		orders.Record("mapper")
		if err == orders.Failure {
			return &route.Error{Status: 503, Code: "UNAVAILABLE"}
		}
		return nil
	})
	var addr *net.AddrError
	if err := a.Listen("success"); !errors.As(err, &addr) {
		t.Fatal(err)
	}

	const valid = `{"name":"Ada"}`
	const start = "middleware guard outer inner "
	const failure = start + "bind controller inner-error outer-out "
	for _, tc := range []struct {
		scenario, body  string
		status          int
		response, trace string
	}{
		{"ok", valid, 200, `"Ada"`, start + "bind controller inner-out outer-out end"},
		{"deny", "{", 403, `{"code":"DENIED"}`, "middleware guard local end"},
		{"malformed", "{", 400, `{"code":"INVALID_ARGUMENT"}`, start + "inner-error outer-out local end"},
		{"invalid", "{}", 400, `{"code":"INVALID_ARGUMENT"}`, start + "bind inner-error outer-out local end"},
		{"fail", valid, 409, `{"code":"CONFLICT"}`, failure + "local end"},
		{"catch", valid, 200, `"handled"`, failure + "end"},
		{"rethrow", valid, 422, `{"code":"WRAPPED"}`, failure + "local global end"},
		{"panic", valid, 500, `{"code":"RECOVERED"}`, start + "bind controller local global end"},
		{"mapper", valid, 503, `{"code":"UNAVAILABLE"}`, failure + "local global mapper end"},
		{"default", valid, 500, `{"code":"INTERNAL"}`, failure + "local global mapper end"},
		{"middleware-panic", valid, 500, `{"code":"INTERNAL"}`, "middleware"},
		{"written", valid, 202, "sent", "middleware end"},
	} {
		t.Run(tc.scenario, func(t *testing.T) {
			orders.Trace = nil
			r := httptest.NewRequest("POST", "/orders/create", strings.NewReader(tc.body))
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Scenario", tc.scenario)
			w := httptest.NewRecorder()
			app.Probe.ServeHTTP(w, r)
			if got := strings.Join(orders.Trace, " "); got != tc.trace || w.Code != tc.status || w.Body.String() != tc.response {
				t.Fatalf("got %d %q [%s], want %d %q [%s]", w.Code, w.Body.String(), got, tc.status, tc.response, tc.trace)
			}
		})
	}
}
