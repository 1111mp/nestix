package gin

import (
	"bytes"
	"context"
	"github.com/1111mp/nestix/route"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func BenchmarkInputPlanHTTP(b *testing.B) {
	for _, kind := range []string{"Empty", "URI", "Query", "JSON", "Mixed"} {
		b.Run(kind, func(b *testing.B) {
			var r route.Route
			switch kind {
			case "Empty":
				r = route.Of("POST /items/:id", func(context.Context, struct{}) (string, error) { return "ok", nil })
			case "URI":
				r = route.Of("POST /items/:id", func(context.Context, struct {
					ID string `uri:"id" json:"-"`
				}) (string, error) {
					return "ok", nil
				})
			case "Query":
				r = route.Of("POST /items/:id", func(context.Context, struct {
					Q string `query:"q" json:"-"`
				}) (string, error) {
					return "ok", nil
				})
			case "JSON":
				r = route.Of("POST /items/:id", func(context.Context, struct {
					Name string `json:"name"`
				}) (string, error) {
					return "ok", nil
				})
			case "Mixed":
				r = route.Of("POST /items/:id", func(context.Context, struct {
					ID   string `uri:"id" json:"-"`
					Q    string `query:"q" json:"-"`
					Name string `json:"name"`
				}) (string, error) {
					return "ok", nil
				})
			}
			h, err := Build("", []route.Route{r})
			if err != nil {
				b.Fatal(err)
			}
			payload := []byte(`{"name":"Ada"}`)
			reader := bytes.NewReader(payload)
			req := httptest.NewRequest(http.MethodPost, "/items/42?q=x", nil)
			req.Body = io.NopCloser(reader)
			req.ContentLength = int64(len(payload))
			req.Header.Set("Content-Type", "application/json")
			w := &discardResponse{header: make(http.Header)}
			h.ServeHTTP(w, req)
			b.ReportAllocs()
			for b.Loop() {
				reader.Reset(payload)
				clear(w.header)
				h.ServeHTTP(w, req)
			}
		})
	}
}
