package runtime_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	adapter "github.com/1111mp/nestix/internal/adapter/gin"
	"github.com/1111mp/nestix/internal/runtime"
	"github.com/1111mp/nestix/route"
)

type discardHTTPResponse struct{ header http.Header }

func (w *discardHTTPResponse) Header() http.Header       { return w.header }
func (*discardHTTPResponse) WriteHeader(int)             {}
func (*discardHTTPResponse) Write(p []byte) (int, error) { return len(p), nil }

// Compare the same endpoint via the adapter and the initialized application.
// Request construction and application initialization are outside timing.
func BenchmarkHTTPHandler(b *testing.B) {
	for _, entry := range []string{"Adapter", "Application"} {
		for _, parallel := range []bool{false, true} {
			b.Run(fmt.Sprintf("%s/Parallel=%v", entry, parallel), func(b *testing.B) {
				h, err := adapter.Build("", []route.Route{route.Of("GET /probe", func(context.Context, struct{}) (string, error) { return "ok", nil })})
				if err != nil {
					b.Fatal(err)
				}
				if entry == "Application" {
					s := runtime.New("", h)
					b.Cleanup(func() {
						ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
						defer cancel()
						if err := s.Close(ctx); err != nil {
							b.Error(err)
						}
					})
					if err := s.Init(b.Context()); err != nil {
						b.Fatal(err)
					}
					h, err = s.Handler()
					if err != nil {
						b.Fatal(err)
					}
				}
				b.ReportAllocs()
				b.ResetTimer()
				if parallel {
					b.RunParallel(func(pb *testing.PB) {
						r := httptest.NewRequest("GET", "/probe", nil)
						w := &discardHTTPResponse{header: make(http.Header)}
						for pb.Next() {
							clear(w.header)
							h.ServeHTTP(w, r)
						}
					})
					return
				}
				r := httptest.NewRequest("GET", "/probe", nil)
				w := &discardHTTPResponse{header: make(http.Header)}
				for b.Loop() {
					clear(w.header)
					h.ServeHTTP(w, r)
				}
			})
		}
	}
}
