package nestix

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/1111mp/nestix/route"
	"github.com/gin-gonic/gin"
)

type guardFunc func(context.Context, http.Header) (context.Context, error)

func (f guardFunc) CanActivate(ctx context.Context, h http.Header) (context.Context, error) {
	return f(ctx, h)
}

func TestGuardOrderAndCancellation(t *testing.T) {
	type key struct{}
	var events []string
	mark := func(name string) guardFunc {
		return func(ctx context.Context, _ http.Header) (context.Context, error) {
			if ctx.Err() != context.Canceled {
				t.Error("lost cancellation")
			}
			events = append(events, name)
			prev, _ := ctx.Value(key{}).(string)
			return context.WithValue(ctx, key{}, prev+name), nil
		}
	}
	a := New(Module{})
	a.Use(func(c *gin.Context) { events = append(events, "mw"); c.Next(); events = append(events, "exit") })
	a.UseFor("GET", "/test", func(c *gin.Context) { events = append(events, "route") })
	a.UseGuards(mark("global"))
	a.UseGlobalGuards(mark("second"))
	r := route.Of("/test", func(ctx context.Context, _ struct{}) (string, error) {
		events = append(events, "call")
		if ctx.Err() != context.Canceled {
			t.Error("lost cancellation")
		}
		return ctx.Value(key{}).(string), nil
	})
	r.Guards = []route.Guard{mark("cookie"), mark("tenant"), mark("admin")}
	r.NewInput = func() any { events = append(events, "bind"); return &struct{}{} }
	h, err := a.handler([]route.Route{r})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequestWithContext(ctx, "GET", "/test", nil))
	if strings.Join(events, ",") != "mw,route,global,second,cookie,tenant,admin,bind,call,exit" || w.Body.String() != `"globalsecondcookietenantadmin"` {
		t.Fatal(events, w.Body.String())
	}
}

func TestGuardEarlyExit(t *testing.T) {
	for _, mode := range []string{"global", "route", "panic", "nil"} {
		t.Run(mode, func(t *testing.T) {
			a := New(Module{})
			calls := 0
			deny := guardFunc(func(context.Context, http.Header) (context.Context, error) {
				calls++
				switch mode {
				case "panic":
					panic("sensitive")
				case "nil":
					return nil, nil
				}
				return nil, &route.Error{Status: 401, Code: "DENIED"}
			})
			never := guardFunc(func(context.Context, http.Header) (context.Context, error) {
				t.Fatal("ran after rejection")
				return nil, nil
			})
			r := route.Route{Path: "POST /test", NewInput: func() any { t.Fatal("bound"); return nil }, Invoke: func(context.Context, any) (any, error) { t.Fatal("called"); return nil, nil }}
			if mode == "global" {
				a.UseGuards(deny)
				r.Guards = []route.Guard{never}
			} else {
				r.Guards = []route.Guard{deny, never}
			}
			h, err := a.handler([]route.Route{r})
			if err != nil {
				t.Fatal(err)
			}
			body := strings.NewReader("{}")
			req := httptest.NewRequest("POST", "/test", body)
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			status, want := 401, `{"code":"DENIED"}`
			if mode == "panic" || mode == "nil" {
				status, want = 500, `{"code":"INTERNAL"}`
			}
			if calls != 1 || body.Len() != 0 || w.Code != status || w.Body.String() != want {
				t.Fatal(calls, body.Len(), w.Code, w.Body.String())
			}
		})
	}
}

func TestNilGuard(t *testing.T) {
	for _, g := range []route.Guard{nil, guardFunc(nil)} {
		a := New(Module{})
		a.UseGuards(g)
		if _, err := a.handler([]route.Route{route.Of("/", func(context.Context, struct{}) (string, error) { return "", nil })}); err == nil {
			t.Fatal("nil guard accepted")
		}
	}
}
