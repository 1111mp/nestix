package gin_test

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/1111mp/nestix/internal/adapter/gin"
	"github.com/1111mp/nestix/route"
)

func TestSnapshotSurvivesNextRequest(t *testing.T) {
	var saved []route.ExecutionContext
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
		if got.Context().Err() != context.Canceled || got.Header.Get("X-ID") != ids[i] || got.URL.Path != "/items/"+ids[i] {
			t.Fatalf("request %d changed after ServeHTTP", i)
		}
	}
}
