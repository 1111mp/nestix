package nestix

import (
	"context"
	"github.com/1111mp/nestix/route"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBodyLimit(t *testing.T) {
	type input struct {
		Name string `json:"name"`
	}
	routes := []route.Route{route.Of("POST /", func(_ context.Context, in input) (string, error) { return in.Name, nil })}
	for _, size := range []int64{0, 16, 2 << 20, -1} {
		app := New(Module{})
		app.SetBodyLimit(size)
		h, err := app.handler(routes)
		if size < 0 {
			if err == nil {
				t.Fatal("negative limit accepted")
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		limit := size
		if limit == 0 {
			limit = 1 << 20
		}
		for _, unknown := range []bool{false, true} {
			for _, extra := range []int{0, 1} {
				body := `{"name":""}` + strings.Repeat(" ", int(limit)-11+extra)
				req := httptest.NewRequest("POST", "/", strings.NewReader(body))
				if unknown {
					req.Body = io.NopCloser(strings.NewReader(body))
					req.ContentLength = -1
				}
				req.Header.Set("Content-Type", "application/json")
				w := httptest.NewRecorder()
				h.ServeHTTP(w, req)
				want := http.StatusOK
				if extra == 1 {
					want = 413
				}
				if w.Code != want {
					t.Fatalf("limit=%d unknown=%v length=%d: %d %s", size, unknown, len(body), w.Code, w.Body)
				}
			}
		}
	}
}

func TestBodyLimitIsolation(t *testing.T) {
	type input struct {
		Name string `json:"name"`
	}
	routes := []route.Route{route.Of("POST /", func(_ context.Context, in input) (string, error) { return in.Name, nil })}
	small, large := New(Module{}), New(Module{})
	small.SetBodyLimit(16)
	large.SetBodyLimit(32)
	a, err := small.handler(routes)
	if err != nil {
		t.Fatal(err)
	}
	b, err := large.handler(routes)
	if err != nil {
		t.Fatal(err)
	}
	small.SetBodyLimit(64)
	for _, tc := range []struct {
		h    http.Handler
		want int
	}{{a, 413}, {b, 200}, {a, 413}} {
		req := httptest.NewRequest("POST", "/", strings.NewReader(`{"name":"abcdefghijkl"}`))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		tc.h.ServeHTTP(w, req)
		if w.Code != tc.want {
			t.Fatalf("configuration leaked: %d", w.Code)
		}
	}
}

func TestFormBodyLimit(t *testing.T) {
	type input struct {
		Name string `form:"name"`
	}
	app := New(Module{})
	app.SetBodyLimit(16)
	h, err := app.handler([]route.Route{route.Of("POST /", func(_ context.Context, in input) (string, error) { return in.Name, nil })})
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []int{11, 12} {
		req := httptest.NewRequest("POST", "/", strings.NewReader("name="+strings.Repeat("x", n)))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		want := 200
		if n == 12 {
			want = 413
		}
		if w.Code != want {
			t.Fatalf("length %d: %d", n+5, w.Code)
		}
	}
}
