package gin_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/1111mp/nestix/internal/adapter/gin"
	"github.com/1111mp/nestix/route"
)

func TestExecutionRequestChangesReachBinding(t *testing.T) {
	type input struct {
		Name string `json:"name"`
		Q    string `query:"q" json:"-"`
	}
	req := httptest.NewRequest("POST", "/items?q=original", strings.NewReader(`{"name":"original"}`))
	req.Header.Set("Content-Type", "application/json")
	r := route.Of("POST /items", func(ctx context.Context, in input) (input, error) {
		ex, ok := route.ExecutionFrom(ctx)
		if !ok || ex.Request() != req || req.Pattern != "/items" {
			t.Fatal("controller did not receive the current request")
		}
		if in.Name != "changed" || in.Q != "changed" {
			t.Fatalf("request changes did not reach binding: %+v", in)
		}
		return in, nil
	})
	r.Interceptors = []route.Interceptor{func(ctx context.Context, next route.Next) (any, error) {
		ex, _ := route.ExecutionFrom(ctx)
		ex.Request().URL.RawQuery = "q=changed"
		ex.Request().Body = io.NopCloser(strings.NewReader(`{"name":"changed"}`))
		return next()
	}}
	h, err := gin.Build("", []route.Route{r})
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusOK || w.Body.String() != `{"name":"changed"}` {
		t.Fatalf("request changes did not reach binding: %d %s", w.Code, w.Body)
	}
}

func TestExecutionRetainsRequestInsteadOfGinContext(t *testing.T) {
	var saved []route.ExecutionContext
	var requests []*http.Request
	r := route.Of("/items/:id", func(ctx context.Context, _ struct{}) (string, error) {
		ex, ok := route.ExecutionFrom(ctx)
		if !ok {
			t.Fatal("missing execution context")
		}
		saved = append(saved, ex)
		return "ok", nil
	})
	h, err := gin.Build("", []route.Route{r})
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{"one", "two"}
	for _, id := range ids {
		parent, cancel := context.WithCancel(t.Context())
		req := httptest.NewRequestWithContext(parent, "GET", "/items/"+id, nil)
		req.Header.Set("X-ID", id)
		requests = append(requests, req)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		cancel()
		req.Header.Values("X-ID")[0] = "changed"
		req.URL.Path = "/changed"
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body)
		}
	}
	if len(saved) != len(ids) {
		t.Fatalf("captured %d requests", len(saved))
	}
	for i, ex := range saved {
		got := ex.Request()
		if got != requests[i] || got.Context().Err() != context.Canceled || got.Header.Get("X-ID") != "changed" || got.URL.Path != "/changed" {
			t.Fatalf("request %d was replaced by a reused Gin context", i)
		}
	}
}
