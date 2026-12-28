package nestix

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/1111mp/nestix/route"
)

func TestInterceptorScopesAndIsolation(t *testing.T) {
	type key struct{}
	var calls atomic.Int32
	type input struct {
		Name string `uri:"name"`
	}
	hello := func(ctx context.Context, in input) (string, error) {
		calls.Add(1)
		return ctx.Value(key{}).(string) + in.Name, nil
	}
	routes := []route.Route{route.Of("/a/:name", hello), route.Of("/b/:name", hello)}
	app := New(Module{})
	app.SetGlobalPrefix("/api")
	app.UseGuards(guardFunc(func(ctx context.Context, _ http.Header) (context.Context, error) {
		return context.WithValue(ctx, key{}, "user:"), nil
	}))
	wrap := func(label string) route.Interceptor {
		return func(ctx context.Context, next route.Next) (any, error) {
			if ctx.Value(key{}) != "user:" {
				t.Error("lost guard context")
			}
			v, err := next()
			if again, e := next(); again != v || e != err {
				t.Error("inconsistent result")
			}
			return label + "(" + v.(string) + ")", err
		}
	}
	app.UseInterceptorsFor("GET", "/a/:name", wrap("a"))
	app.UseInterceptors(wrap("global"))
	app.UseInterceptors(wrap("second"))
	app.UseInterceptorsFor("GET", "/a/:name", wrap("b"))
	h, err := app.handler(routes)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := range 32 {
		wg.Go(func() {
			name := fmt.Sprint(i)
			path, want := "a/", "a(b(user:"+name+"))"
			if i%2 == 1 {
				path, want = "b/", "user:"+name
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest("GET", "/api/"+path+name, nil))
			if w.Code != 200 || w.Body.String() != `"global(second(`+want+`))"` {
				t.Error(w.Code, w.Body.String())
			}
		})
	}
	wg.Wait()
	if calls.Load() != 32 {
		t.Fatal(calls.Load())
	}
}

func TestInterceptorFailure(t *testing.T) {
	for _, mode := range []string{"short", "error", "panic", "invoke panic", "after"} {
		t.Run(mode, func(t *testing.T) {
			calls, mapped := 0, 0
			business := errors.New("private")
			app := New(Module{})
			app.SetErrorMapper(func(err error) *route.Error {
				mapped++
				if !errors.Is(err, business) {
					t.Fatal(err)
				}
				return &route.Error{Status: 409, Code: "CONFLICT"}
			})
			app.UseInterceptors(func(ctx context.Context, next route.Next) (any, error) {
				switch mode {
				case "short":
					return nil, business
				case "panic":
					panic("private")
				}
				_, err := next()
				if mode == "after" {
					panic("private")
				}
				if _, again := next(); again != err {
					t.Fatal("error not cached")
				}
				return nil, fmt.Errorf("wrapped: %w", err)
			})
			r := route.Of("/", func(context.Context, struct{}) (string, error) {
				calls++
				if mode == "invoke panic" {
					panic("private")
				}
				return "", business
			})
			h, err := app.handler([]route.Route{r})
			if err != nil {
				t.Fatal(err)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
			n, m, status, body := 1, 0, 500, `{"code":"INTERNAL"}`
			if mode == "short" || mode == "panic" {
				n = 0
			}
			if mode == "short" || mode == "error" {
				m, status, body = 1, 409, `{"code":"CONFLICT"}`
			}
			if calls != n || mapped != m || w.Code != status || w.Body.String() != body {
				t.Fatal(calls, mapped, w.Code, w.Body.String())
			}
		})
	}
}

func TestInterceptorRegistration(t *testing.T) {
	for _, mode := range []string{"global", "local", "unknown"} {
		app := New(Module{})
		switch mode {
		case "global":
			app.UseInterceptors(nil)
		case "local":
			app.UseInterceptorsFor("GET", "/", nil)
		case "unknown":
			app.UseInterceptorsFor("GET", "/missing", func(_ context.Context, next route.Next) (any, error) { return next() })
		}
		r := route.Of("/", func(context.Context, struct{}) (string, error) { return "", nil })
		if _, err := app.handler([]route.Route{r}); err == nil || !strings.Contains(err.Error(), "interceptor") {
			t.Fatal(mode, err)
		}
	}
}
