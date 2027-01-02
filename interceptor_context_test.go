package nestix

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/1111mp/nestix/route"
)

type continuationKey string
type nilNextContext struct{ context.Context }
type continuationPipe func(context.Context, any, route.ArgumentMetadata) error

func (f continuationPipe) Transform(ctx context.Context, in any, metadata route.ArgumentMetadata) error {
	return f(ctx, in, metadata)
}

func contextApp(t *testing.T, r route.Route, configure func(*App)) http.Handler {
	t.Helper()
	lifecycleAssembly(t, []NodeV1{{New: func() *struct{} { return &struct{}{} }, Routes: func(any) []route.Route { return []route.Route{r} }}})
	a := New(Module{})
	closeTestApp(t, a)
	if configure != nil {
		configure(a)
	}
	if err := a.Init(t.Context()); err != nil {
		t.Fatal(err)
	}
	h, err := a.Handler()
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestInterceptorContextContinuation(t *testing.T) {
	var request *http.Request
	calls := 0
	r := route.Of("/probe", func(ctx context.Context, _ struct{}) (string, error) {
		calls++
		if ctx.Value(continuationKey("global")) != "g" || ctx.Value(continuationKey("route")) != "r" {
			t.Error("lost nested context values")
		}
		ex, ok := route.ExecutionFrom(ctx)
		if !ok || ex.Request() != request || request.Context().Value(continuationKey("global")) != nil {
			t.Error("replaced request or lost metadata")
		}
		return "ok", nil
	})
	r.Interceptors = []route.Interceptor{func(ctx context.Context, next route.Next) (any, error) {
		if ctx.Value(continuationKey("global")) != "g" {
			t.Error("global context missing")
		}
		return next(context.WithValue(ctx, continuationKey("route"), "r"))
	}, func(ctx context.Context, next route.Next) (any, error) {
		if ctx.Value(continuationKey("route")) != "r" {
			t.Error("route context missing")
		}
		return next()
	}}
	r.Pipes = []route.PipeTransform{continuationPipe(func(ctx context.Context, _ any, _ route.ArgumentMetadata) error {
		if ctx.Value(continuationKey("global")) != "g" || ctx.Value(continuationKey("route")) != "r" {
			t.Error("pipe lost derived context")
		}
		return nil
	})}
	h := contextApp(t, r, func(a *App) {
		a.UseGlobalInterceptors(func(ctx context.Context, next route.Next) (any, error) {
			value, err := next(context.WithValue(ctx, continuationKey("global"), "g"))
			again, e := next(context.WithValue(ctx, continuationKey("global"), "ignored"))
			if value != again || err != e {
				t.Error("replay changed")
			}
			return value, err
		})
		a.UseInterceptorsFor("GET", "/probe", func(ctx context.Context, next route.Next) (any, error) { return next(ctx) })
	})
	request = httptest.NewRequest("GET", "/probe", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, request)
	if w.Code != 200 || w.Body.String() != `"ok"` || calls != 1 {
		t.Fatal(w.Code, w.Body.String(), calls)
	}
}

func TestInterceptorNextArguments(t *testing.T) {
	calls := 0
	r := route.Of("/probe", func(context.Context, struct{}) (string, error) { calls++; return "ok", nil })
	r.Interceptors = []route.Interceptor{func(ctx context.Context, next route.Next) (any, error) {
		var typedNil *nilNextContext
		other := r.RequestContext(httptest.NewRequest("GET", "/other", nil), "/other")
		for _, args := range [][]context.Context{{nil}, {typedNil}, {ctx, ctx}, {context.Background()}, {other}} {
			if _, err := next(args...); !errors.Is(err, route.ErrInvalidNextContext) {
				t.Errorf("invalid arguments accepted: %v", err)
			}
		}
		if calls != 0 {
			t.Error("invalid call executed downstream")
		}
		value, err := next()
		again, e := next(ctx)
		if value != again || err != e {
			t.Error("replay changed")
		}
		if _, e := next(nil); !errors.Is(e, route.ErrInvalidNextContext) {
			t.Error("invalid replay was accepted")
		}
		return value, err
	}}
	h := contextApp(t, r, nil)
	checkResponse(t, h, "GET", "/probe", 200, `"ok"`)
	if calls != 1 {
		t.Fatal(calls)
	}
}

func TestInterceptorFailureContext(t *testing.T) {
	for _, mode := range []string{"error", "panic", "binding", "outer-error", "outer-panic", "short-circuit"} {
		t.Run(mode, func(t *testing.T) {
			failure := errors.New("failure")
			called := 0
			r := route.Of("POST /probe", func(ctx context.Context, _ struct {
				Value string `json:"value"`
			}) (string, error) {
				called++
				if ctx.Value(continuationKey("trace")) != "child" {
					t.Error("lost child context")
				}
				switch mode {
				case "error":
					return "", failure
				case "panic":
					panic(failure)
				}
				return "ok", nil
			})
			r.Interceptors = []route.Interceptor{func(ctx context.Context, next route.Next) (any, error) {
				if mode == "short-circuit" {
					return "cached", nil
				}
				child, cancel := context.WithCancel(context.WithValue(ctx, continuationKey("trace"), "child"))
				defer cancel()
				out, err := next(child)
				if mode == "outer-error" {
					return nil, failure
				}
				if mode == "outer-panic" {
					panic(failure)
				}
				return out, err
			}}
			r.Filters = []route.ExceptionFilter{route.Catch[error](func(ctx context.Context, err error) *route.Error {
				outer := mode == "outer-error" || mode == "outer-panic"
				if outer {
					if ctx.Value(continuationKey("trace")) != nil {
						t.Error("outer failure inherited completed child")
					}
				} else {
					if ctx.Value(continuationKey("trace")) != "child" || ctx.Err() != context.Canceled {
						t.Error("lost failed child context or cancellation")
					}
				}
				if (mode == "error" || mode == "outer-error") && !errors.Is(err, failure) {
					t.Error("lost error identity")
				}
				if (mode == "panic" || mode == "outer-panic") && !errors.Is(err, route.PanicError{}) {
					t.Error("lost panic mapping")
				}
				return &route.Error{Status: 409, Code: "FILTERED"}
			})}
			h := contextApp(t, r, nil)
			req := httptest.NewRequest("POST", "/probe", nil)
			// Empty body is invalid for binding; successful cases use an explicit DTO.
			if mode != "binding" {
				req = httptest.NewRequest("POST", "/probe", strings.NewReader(`{"value":"ok"}`))
			}
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			if mode == "short-circuit" {
				if w.Code != 200 || called != 0 {
					t.Fatal(w.Code, called)
				}
			} else if w.Code != 409 {
				t.Fatal(w.Code, w.Body.String())
			}
		})
	}
}

func TestInterceptorContextCancellation(t *testing.T) {
	for _, mode := range []string{"parent", "deadline"} {
		t.Run(mode, func(t *testing.T) {
			entered := make(chan struct{})
			done := make(chan struct{})
			parent, cancel := context.WithCancel(t.Context())
			defer cancel()
			var got error
			r := route.Of("/probe", func(ctx context.Context, _ struct{}) (string, error) {
				close(entered)
				<-ctx.Done()
				got = ctx.Err()
				return "ok", nil
			})
			r.Interceptors = []route.Interceptor{func(ctx context.Context, next route.Next) (any, error) {
				if mode == "deadline" {
					child, end := context.WithDeadline(ctx, time.Now().Add(-time.Second))
					defer end()
					return next(child)
				}
				return next(context.WithValue(ctx, continuationKey("trace"), "child"))
			}}
			h := contextApp(t, r, nil)
			go func() {
				defer close(done)
				h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(parent, "GET", "/probe", nil))
			}()
			select {
			case <-entered:
			case <-time.After(3 * time.Second):
				t.Fatal("controller not entered")
			}
			cancel()
			select {
			case <-done:
			case <-time.After(3 * time.Second):
				t.Fatal("cancellation not propagated")
			}
			want := context.Canceled
			if mode == "deadline" {
				want = context.DeadlineExceeded
			}
			if !errors.Is(got, want) {
				t.Fatal(got)
			}
		})
	}
}

func TestInterceptorContextPanicReplay(t *testing.T) {
	marker := &struct{}{}
	calls := 0
	r := route.Of("/probe", func(ctx context.Context, _ struct{}) (string, error) {
		calls++
		if ctx.Value(continuationKey("trace")) != "first" {
			t.Error("context changed")
		}
		panic(marker)
	})
	r.Interceptors = []route.Interceptor{func(ctx context.Context, next route.Next) (any, error) {
		for _, value := range []string{"first", "ignored"} {
			func() {
				defer func() {
					if recover() != marker {
						t.Error("panic identity changed")
					}
				}()
				next(context.WithValue(ctx, continuationKey("trace"), value))
				t.Error("panic not replayed")
			}()
		}
		return "recovered", nil
	}}
	h := contextApp(t, r, nil)
	checkResponse(t, h, "GET", "/probe", 200, `"recovered"`)
	if calls != 1 {
		t.Fatal(calls)
	}
}

func TestInterceptorConcurrentContextIsolation(t *testing.T) {
	failure := errors.New("failed")
	r := route.Of("/probe", func(ctx context.Context, _ struct{}) (string, error) {
		ex, _ := route.ExecutionFrom(ctx)
		if ctx.Value(continuationKey("id")) != ex.Request().Header.Get("ID") {
			t.Error("cross-request controller context")
		}
		return "", failure
	})
	r.Interceptors = []route.Interceptor{func(ctx context.Context, next route.Next) (any, error) {
		ex, _ := route.ExecutionFrom(ctx)
		return next(context.WithValue(ctx, continuationKey("id"), ex.Request().Header.Get("ID")))
	}}
	r.Filters = []route.ExceptionFilter{route.Catch[error](func(ctx context.Context, err error) *route.Error {
		if !errors.Is(err, failure) {
			t.Error(err)
		}
		return &route.Error{Status: 409, Code: ctx.Value(continuationKey("id")).(string)}
	})}
	h := contextApp(t, r, nil)
	var wg sync.WaitGroup
	for i := range 64 {
		wg.Go(func() {
			id := strconv.Itoa(i)
			request := httptest.NewRequest("GET", "/probe", nil)
			request.Header.Set("ID", id)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, request)
			if w.Code != 409 || w.Body.String() != `{"code":"`+id+`"}` {
				t.Error(w.Code, w.Body.String())
			}
		})
	}
	wg.Wait()
}
