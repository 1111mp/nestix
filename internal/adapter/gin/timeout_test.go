package gin

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/1111mp/nestix/route"
)

func TestTimeoutBindingPanicReplay(t *testing.T) {
	marker := new(int)
	inputs, invoked := 0, false
	r := route.Of("POST /work", func(context.Context, struct {
		Name string `json:"name"`
	}) (string, error) {
		invoked = true
		return "unexpected", nil
	})
	original := r.NewInput
	r.NewInput = func() any { inputs++; return original() }
	r.Interceptors = []route.Interceptor{func(_ context.Context, next route.Next) (any, error) {
		for range 2 {
			func() {
				defer func() {
					if recover() != marker {
						t.Error("binding panic replay changed identity")
					}
				}()
				next()
			}()
		}
		return "recovered", nil
	}}
	h, err := BuildWithMapper("", []route.Route{r}, nil, Middleware{RequestTimeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "/work", nil)
	req.Header.Set("Content-Type", "application/json")
	req.Body = panicTimeoutBody{marker}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if invoked || inputs != 1 || w.Code != 200 || w.Body.String() != `"recovered"` {
		t.Fatal(invoked, inputs, w.Code, w.Body.String())
	}
}

type testTimeoutGuard func(context.Context, http.Header) (context.Context, error)

func (f testTimeoutGuard) CanActivate(ctx context.Context, h http.Header) (context.Context, error) {
	return f(ctx, h)
}

type panicTimeoutBody struct{ value any }

func (p panicTimeoutBody) Read([]byte) (int, error) { panic(p.value) }
func (panicTimeoutBody) Close() error               { return nil }

func timeoutCleanupSignal(r *route.Route) <-chan struct{} {
	completed := make(chan struct{})
	r.BeginScope = func(ctx context.Context) (context.Context, func()) {
		return ctx, func() { close(completed) }
	}
	return completed
}

func waitTimeoutCleanup(t *testing.T, completed <-chan struct{}) {
	t.Helper()
	select {
	case <-completed:
	case <-time.After(3 * time.Second):
		t.Fatal("business cleanup did not complete")
	}
}

func TestTimeoutGuardAndFilterBoundary(t *testing.T) {
	for _, stage := range []string{"guard", "interceptor"} {
		t.Run(stage, func(t *testing.T) {
			invoked, filtered := false, false
			observed := make(chan error, 1)
			r := route.Of("/work", func(context.Context, struct{}) (string, error) {
				invoked = true
				return "ok", nil
			})
			wait := func(ctx context.Context) error {
				<-ctx.Done()
				observed <- ctx.Err()
				return ctx.Err()
			}
			if stage == "guard" {
				r.Guards = []route.Guard{testTimeoutGuard(func(ctx context.Context, _ http.Header) (context.Context, error) {
					return ctx, wait(ctx)
				})}
			} else {
				r.Interceptors = []route.Interceptor{func(ctx context.Context, _ route.Next) (any, error) { return nil, wait(ctx) }}
			}
			r.Filters = []route.ExceptionFilter{route.Catch[error](func(context.Context, error) *route.Error {
				filtered = true
				return &route.Error{Status: 409, Code: "FILTERED"}
			})}
			completed := timeoutCleanupSignal(&r)
			h, err := BuildWithMapper("", []route.Route{r}, nil, Middleware{RequestTimeout: 25 * time.Millisecond})
			if err != nil {
				t.Fatal(err)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest("GET", "/work", nil))
			if err := <-observed; !errors.Is(err, context.DeadlineExceeded) {
				t.Fatal(err)
			}
			waitTimeoutCleanup(t, completed)
			if w.Code != 408 || filtered || invoked {
				t.Fatal(w.Code, filtered, invoked)
			}
		})
	}
}

func TestTimeoutLatePanicLogging(t *testing.T) {
	var logs bytes.Buffer
	release := make(chan struct{})
	r := route.Of("/work", func(ctx context.Context, _ struct{}) (string, error) {
		<-release
		panic("late-failure")
	})
	completed := timeoutCleanupSignal(&r)
	h, err := BuildWithMapper("", []route.Route{r}, nil, Middleware{
		RequestTimeout: 100 * time.Millisecond,
		ErrorLogger:    slog.New(slog.NewJSONHandler(&logs, nil)),
	})
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/work", nil))
	close(release)
	waitTimeoutCleanup(t, completed)
	if w.Code != 408 || w.Body.String() != `{"code":"REQUEST_TIMEOUT"}` {
		t.Fatal(w.Code, w.Body.String())
	}
	log := logs.String()
	if strings.Count(log, `"msg"`) != 1 || !strings.Contains(log, `"cause":"late-failure"`) || !strings.Contains(log, `"stack":`) || !strings.Contains(log, `"status_at_fault":0`) {
		t.Fatal(log)
	}
}

func BenchmarkRequestTimeout(b *testing.B) {
	for _, mode := range []string{"Disabled", "Enabled", "Exempt"} {
		for _, parallel := range []bool{false, true} {
			b.Run(fmt.Sprintf("%s/Parallel=%v", mode, parallel), func(b *testing.B) {
				mw := Middleware{}
				if mode != "Disabled" {
					mw.RequestTimeout = time.Minute
				}
				if mode == "Exempt" {
					mw.RouteTimeouts = map[Endpoint]time.Duration{{"GET", "/work"}: 0}
				}
				routes := []route.Route{
					route.Of("/work", func(context.Context, struct{}) (string, error) { return "ok", nil }),
					route.Of("/other", func(context.Context, struct{}) (string, error) { return "ok", nil }),
				}
				h, err := BuildWithMapper("", routes, nil, mw)
				if err != nil {
					b.Fatal(err)
				}
				b.ReportAllocs()
				b.ResetTimer()
				if parallel {
					b.RunParallel(func(pb *testing.PB) {
						req := httptest.NewRequest("GET", "/work", nil)
						w := &discardResponse{header: make(http.Header)}
						for pb.Next() {
							clear(w.header)
							h.ServeHTTP(w, req)
						}
					})
					return
				}
				req := httptest.NewRequest("GET", "/work", nil)
				w := &discardResponse{header: make(http.Header)}
				for b.Loop() {
					clear(w.header)
					h.ServeHTTP(w, req)
				}
			})
		}
	}
}

func TestTimeoutQueryBinding(t *testing.T) {
	for _, query := range []string{"q=Ada", "q=%zz"} {
		t.Run(query, func(t *testing.T) {
			invoked := false
			r := route.Of("/items/:id", func(ctx context.Context, in struct {
				ID string `uri:"id"`
				Q  string `query:"q"`
			}) (string, error) {
				invoked = true
				if in.ID != "42" || in.Q != "Ada" {
					t.Error(in)
				}
				ex, _ := route.ExecutionFrom(ctx)
				if ex.Request().Body != http.NoBody {
					t.Error("network body exposed to worker")
				}
				if got := fmt.Sprintf("%v %#v", ex.Request().Context(), ex.Request().Context()); strings.Contains(got, "events:") || strings.Contains(got, "releaseScope:") {
					t.Error("context formatting exposed mutable execution state", got)
				}
				return "ok", nil
			})
			h, err := BuildWithMapper("", []route.Route{r}, nil, Middleware{RequestTimeout: time.Second})
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest("GET", "/items/42?"+query, nil)
			// This input has no body fields: no body read or binding handshake
			// is needed, even if a client sends an unread body.
			req.Body = panicTimeoutBody{"unexpected read"}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			if query == "q=Ada" {
				if !invoked || w.Code != 200 || w.Body.String() != `"ok"` {
					t.Fatal(invoked, w.Code, w.Body.String())
				}
			} else if invoked || w.Code != 400 || w.Body.String() != `{"code":"INVALID_ARGUMENT"}` {
				t.Fatal(invoked, w.Code, w.Body.String())
			}
		})
	}
}

type timeoutBodyInput struct {
	ID   string `uri:"id"`
	Name string `json:"name" form:"name"`
}

func TestTimeoutFormBinding(t *testing.T) {
	r := route.Of("POST /items/:id", func(_ context.Context, in timeoutBodyInput) (string, error) {
		if in.ID != "42" || in.Name != "Ada" {
			t.Error(in)
		}
		return "ok", nil
	})
	h, err := BuildWithMapper("", []route.Route{r}, nil, Middleware{RequestTimeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "/items/42", strings.NewReader("name=Ada"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 200 || w.Body.String() != `"ok"` {
		t.Fatal(w.Code, w.Body.String())
	}
}

type blockedTimeoutBody struct {
	io.Reader
	once    sync.Once
	entered chan struct{}
	release chan struct{}
}

func (b *blockedTimeoutBody) Read(p []byte) (int, error) {
	b.once.Do(func() { close(b.entered); <-b.release })
	return b.Reader.Read(p)
}
func (*blockedTimeoutBody) Close() error { return nil }

func TestTimeoutDuringBodyBinding(t *testing.T) {
	invoked := false
	workerContext := make(chan context.Context, 1)
	r := route.Of("POST /items", func(context.Context, timeoutBodyInput) (string, error) {
		invoked = true
		return "unexpected", nil
	})
	r.Interceptors = []route.Interceptor{func(ctx context.Context, next route.Next) (any, error) {
		workerContext <- ctx
		return next()
	}}
	completed := timeoutCleanupSignal(&r)
	h, err := BuildWithMapper("", []route.Route{r}, nil, Middleware{RequestTimeout: 100 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	body := &blockedTimeoutBody{Reader: strings.NewReader(`{"name":"Ada"}`), entered: make(chan struct{}), release: make(chan struct{})}
	unblock := sync.OnceFunc(func() { close(body.release) })
	defer unblock()
	req := httptest.NewRequest("POST", "/items", nil)
	req.Body = body
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	done := make(chan struct{})
	go func() { defer close(done); h.ServeHTTP(w, req) }()
	select {
	case <-body.entered:
	case <-time.After(3 * time.Second):
		t.Fatal("body read did not start")
	}
	ctx := <-workerContext
	<-ctx.Done()
	select {
	case <-done:
		t.Fatal("returned while the body binding still owned the writer")
	default:
	}
	unblock()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("request did not finish after body read")
	}
	waitTimeoutCleanup(t, completed)
	if invoked || ctx.Err() != context.DeadlineExceeded || w.Code != 408 || w.Body.String() != `{"code":"REQUEST_TIMEOUT"}` {
		t.Fatal(invoked, ctx.Err(), w.Code, w.Body.String())
	}
}

func BenchmarkRequestTimeoutBinding(b *testing.B) {
	for _, scenario := range []string{"Query", "JSON", "Form"} {
		for _, enabled := range []bool{false, true} {
			b.Run(fmt.Sprintf("%s/Enabled=%v", scenario, enabled), func(b *testing.B) {
				var r route.Route
				method, path, contentType, body := "POST", "/items/42", "application/json", `{"name":"Ada"}`
				if scenario == "Query" {
					method, path, body = "GET", "/items/42?expand=items", ""
					r = route.Of("/items/:id", func(context.Context, comparisonInput) (string, error) { return "ok", nil })
				} else {
					r = route.Of("POST /items/:id", func(context.Context, timeoutBodyInput) (string, error) { return "ok", nil })
					if scenario == "Form" {
						contentType, body = "application/x-www-form-urlencoded", "name=Ada"
					}
				}
				mw := Middleware{}
				if enabled {
					mw.RequestTimeout = time.Minute
				}
				h, err := BuildWithMapper("", []route.Route{r}, nil, mw)
				if err != nil {
					b.Fatal(err)
				}
				payload := []byte(body)
				reader := bytes.NewReader(payload)
				req := httptest.NewRequest(method, path, reader)
				req.Body = io.NopCloser(reader)
				req.Header.Set("Content-Type", contentType)
				w := &discardResponse{header: make(http.Header)}
				b.ReportAllocs()
				for b.Loop() {
					reader.Reset(payload)
					clear(w.header)
					h.ServeHTTP(w, req)
				}
			})
		}
	}
}
