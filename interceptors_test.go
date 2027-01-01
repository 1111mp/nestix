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
	app.UseGuards(guardFunc(func(ctx context.Context, h http.Header) (context.Context, error) {
		return context.WithValue(ctx, key{}, h.Get("X-User")), nil
	}))
	wrap := func(label string) route.Interceptor {
		return func(ctx context.Context, next route.Next) (any, error) {
			if ctx.Value(key{}) == nil {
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
			user := fmt.Sprintf("user%d:", i)
			path, want := "a/", "a(b("+user+name+"))"
			if i%2 == 1 {
				path, want = "b/", user+name
			}
			w := httptest.NewRecorder()
			req := httptest.NewRequest("GET", "/api/"+path+name, nil)
			req.Header.Set("X-User", user)
			h.ServeHTTP(w, req)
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

func TestInterceptorPanicReplay(t *testing.T) {
	failure := errors.New("private controller panic")
	calls := 0
	a := New(Module{})
	a.UseInterceptors(func(_ context.Context, next route.Next) (any, error) {
		for range 2 {
			func() {
				defer func() {
					if got := recover(); got != failure {
						t.Errorf("panic = %v, want original panic", got)
					}
				}()
				_, _ = next()
				t.Error("next did not replay panic")
			}()
		}
		return "recovered", nil
	})
	h, err := a.handler([]route.Route{route.Of("/", func(context.Context, struct{}) (string, error) {
		calls++
		panic(failure)
	})})
	if err != nil {
		t.Fatal(err)
	}
	checkResponse(t, h, "GET", "/", 200, `"recovered"`)
	if calls != 1 {
		t.Fatalf("controller executed %d times", calls)
	}
}

func TestInterceptorInputBoundary(t *testing.T) {
	type input struct {
		Value int `json:"value" binding:"required"`
	}
	for _, tc := range []struct {
		name, body    string
		status        int
		response      string
		inputs, calls int
	}{
		{"short", "{", 200, `"cached"`, 0, 0},
		{"success", `{"value":7}`, 200, "7", 1, 1},
		{"malformed", "{", 400, `{"code":"INVALID_ARGUMENT"}`, 1, 0},
		{"validation", "{}", 400, `{"code":"INVALID_ARGUMENT"}`, 1, 0},
		{"media", "{}", 415, `{"code":"UNSUPPORTED_MEDIA_TYPE"}`, 1, 0},
		{"size", strings.Repeat(" ", 1<<20+1), 413, `{"code":"BODY_TOO_LARGE"}`, 1, 0},
		{"input panic", "{}", 500, `{"code":"INTERNAL"}`, 1, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inputs, calls, mapped := 0, 0, 0
			r := route.Of("PUT /", func(_ context.Context, in input) (int, error) {
				calls++
				return in.Value, nil
			})
			r.NewInput = func() any {
				inputs++
				if tc.name == "input panic" {
					panic("private")
				}
				return new(input)
			}
			a := New(Module{})
			var observed error
			a.UseInterceptors(func(_ context.Context, next route.Next) (any, error) {
				if inputs != 0 {
					t.Fatal("input created before interceptor")
				}
				if tc.name == "short" {
					return "cached", nil
				}
				v, err := next()
				if again, e := next(); again != v || e != err {
					t.Fatal("inconsistent next")
				}
				observed = err
				return v, err
			})
			a.SetErrorMapper(func(err error) *route.Error {
				mapped++
				if err != observed || err == nil {
					t.Fatal("mapper did not receive the propagated error")
				}
				return nil
			})
			h, err := a.handler([]route.Route{r})
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest("PUT", "/", strings.NewReader(tc.body))
			if tc.name != "media" {
				req.Header.Set("Content-Type", "application/json")
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			wantMapped := 0
			if tc.status >= 400 && tc.status < 500 {
				wantMapped = 1
			}
			if inputs != tc.inputs || calls != tc.calls || mapped != wantMapped || w.Code != tc.status || w.Body.String() != tc.response {
				t.Fatal(inputs, calls, mapped, w.Code, w.Body.String())
			}
		})
	}
}
