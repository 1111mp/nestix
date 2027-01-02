package nestix

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/1111mp/nestix/route"
	"github.com/gin-gonic/gin"
)

func TestRequestTimeoutConfiguration(t *testing.T) {
	lifecycleAssembly(t, []NodeV1{{New: func() *struct{} { return &struct{}{} }, Routes: func(any) []route.Route {
		var routes []route.Route
		for _, path := range []string{"/global", "/override", "/exempt"} {
			routes = append(routes, route.Of(path, func(ctx context.Context, _ struct{}) (int, error) {
				deadline, ok := ctx.Deadline()
				if !ok {
					return 0, nil
				}
				return int(time.Until(deadline).Round(time.Second) / time.Second), nil
			}))
		}
		return routes
	}}})
	a := New(Module{})
	closeTestApp(t, a)
	a.SetGlobalPrefix("/api")
	if err := a.SetRequestTimeout(10 * time.Second); err != nil {
		t.Fatal(err)
	}
	if err := a.SetRequestTimeoutFor("GET", "/override", 20*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := a.SetRequestTimeoutFor("GET", "/exempt", 0); err != nil {
		t.Fatal(err)
	}
	for _, set := range []func() error{
		func() error { return a.SetRequestTimeout(-1) },
		func() error { return a.SetRequestTimeoutFor("GET", "/override", -1) },
	} {
		if err := set(); err == nil {
			t.Fatal("negative timeout accepted")
		}
	}
	if err := a.Init(t.Context()); err != nil {
		t.Fatal(err)
	}
	h, err := a.Handler()
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{"global": "10", "override": "20", "exempt": "0"} {
		checkResponse(t, h, "GET", "/api/"+path, 200, want)
	}
	if err := a.SetRequestTimeout(0); !errors.Is(err, ErrConfigurationFrozen) {
		t.Fatal(err)
	}
	if err := a.SetRequestTimeoutFor("GET", "/global", 0); !errors.Is(err, ErrConfigurationFrozen) {
		t.Fatal(err)
	}
	b := New(Module{})
	closeTestApp(t, b)
	if err := b.SetRequestTimeoutFor("GET", "/missing", 0); err != nil {
		t.Fatal(err)
	}
	if err := b.Init(t.Context()); err == nil || !strings.Contains(err.Error(), "unknown request timeout routes") {
		t.Fatal(err)
	}
}

func TestRequestTimeoutReturnsBeforeBusinessAndIsolatesRequests(t *testing.T) {
	release := make(chan struct{})
	done := make(chan struct{})
	canceled := make(chan error, 1)
	r := route.Of("/probe", func(ctx context.Context, _ struct{}) (string, error) {
		ex, _ := route.ExecutionFrom(ctx)
		if ex.Request().Header.Get("X-Fast") != "" {
			return "fast", nil
		}
		defer close(done)
		<-ctx.Done()
		canceled <- ctx.Err()
		<-release
		if ex.Request().Header.Get("X-State") != "before" {
			t.Error("middleware changed business request snapshot")
		}
		return "late", nil
	})
	h := contextApp(t, r, func(a *App) {
		if err := a.SetRequestTimeout(100 * time.Millisecond); err != nil {
			t.Fatal(err)
		}
		a.SetErrorLogger(nil)
		a.Use(func(c *gin.Context) {
			c.Next()
			c.Request.Header.Set("X-State", "after")
		})
	})
	// Use real HTTP: a recorder cannot prove the response is flushed
	// and complete while business execution is still blocked.
	server := httptest.NewServer(h)
	defer server.Close()
	defer func() {
		close(release)
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Error("business did not finish after release")
		}
	}()
	client := &http.Client{Timeout: 2 * time.Second}
	req, _ := http.NewRequest("GET", server.URL+"/probe", nil)
	req.Header.Set("X-State", "before")
	response, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil || response.StatusCode != 408 || string(body) != `{"code":"REQUEST_TIMEOUT"}` {
		t.Fatal(response.StatusCode, string(body), err)
	}
	select {
	case <-done:
		t.Fatal("business unexpectedly finished before being released")
	default:
	}
	select {
	case err := <-canceled:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("business did not observe its deadline")
	}
	req = httptest.NewRequest("GET", "/probe", nil)
	req.Header.Set("X-Fast", "yes")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 200 || w.Body.String() != `"fast"` {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestRequestTimeoutCancellationAndBusinessErrors(t *testing.T) {
	for _, mode := range []string{"client", "parent-deadline", "business-error", "interceptor-deadline"} {
		t.Run(mode, func(t *testing.T) {
			entered := make(chan struct{})
			businessDone := make(chan error, 1)
			r := route.Of("/probe", func(ctx context.Context, _ struct{}) (string, error) {
				close(entered)
				if mode != "business-error" {
					<-ctx.Done()
					businessDone <- ctx.Err()
					return "", ctx.Err()
				}
				return "", context.DeadlineExceeded
			})
			if mode == "interceptor-deadline" {
				r.Interceptors = []route.Interceptor{func(ctx context.Context, next route.Next) (any, error) {
					child, cancel := context.WithTimeout(ctx, 10*time.Millisecond)
					defer cancel()
					return next(child)
				}}
			}
			h := contextApp(t, r, func(a *App) {
				if err := a.SetRequestTimeout(time.Hour); err != nil {
					t.Fatal(err)
				}
				a.SetErrorMapper(func(error) *route.Error { return &route.Error{Status: 409, Code: "BUSINESS"} })
			})
			ctx, cancel := context.WithCancel(t.Context())
			if mode == "parent-deadline" {
				cancel()
				ctx, cancel = context.WithTimeout(t.Context(), 100*time.Millisecond)
			}
			defer cancel()
			w := httptest.NewRecorder()
			finished := make(chan struct{})
			go func() {
				defer close(finished)
				h.ServeHTTP(w, httptest.NewRequestWithContext(ctx, "GET", "/probe", nil))
			}()
			select {
			case <-entered:
			case <-time.After(3 * time.Second):
				t.Fatal("controller was not entered")
			}
			if mode == "client" {
				cancel()
			}
			select {
			case <-finished:
			case <-time.After(3 * time.Second):
				t.Fatal("request did not complete")
			}
			if mode != "business-error" {
				want := context.DeadlineExceeded
				if mode == "client" {
					want = context.Canceled
				}
				if err := <-businessDone; !errors.Is(err, want) {
					t.Fatal(err)
				}
			}
			switch mode {
			case "client":
				if w.Body.Len() != 0 {
					t.Fatal(w.Body.String())
				}
			case "parent-deadline":
				if w.Code != 408 || w.Body.String() != `{"code":"REQUEST_TIMEOUT"}` {
					t.Fatal(w.Code, w.Body.String())
				}
			default:
				if w.Code != 409 || w.Body.String() != `{"code":"BUSINESS"}` {
					t.Fatal(w.Code, w.Body.String())
				}
			}
		})
	}
}
