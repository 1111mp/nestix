package gin

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/1111mp/nestix/route"
)

func BenchmarkInterceptorChain(b *testing.B) {
	for _, count := range []int{0, 1, 4, 8} {
		for _, parallel := range []bool{false, true} {
			b.Run(fmt.Sprintf("Layers=%d/Parallel=%v", count, parallel), func(b *testing.B) {
				r := route.Of("/probe", func(context.Context, struct{}) (string, error) { return "ok", nil })
				for range count {
					r.Interceptors = append(r.Interceptors, func(_ context.Context, next route.Next) (any, error) { return next() })
				}
				h, err := Build("", []route.Route{r})
				if err != nil {
					b.Fatal(err)
				}
				b.ReportAllocs()
				if parallel {
					b.RunParallel(func(pb *testing.PB) {
						req := httptest.NewRequest("GET", "/probe", nil)
						w := &discardResponse{header: make(http.Header)}
						for pb.Next() {
							clear(w.header)
							h.ServeHTTP(w, req)
						}
					})
					return
				}
				req := httptest.NewRequest("GET", "/probe", nil)
				w := &discardResponse{header: make(http.Header)}
				for b.Loop() {
					clear(w.header)
					h.ServeHTTP(w, req)
				}
			})
		}
	}
}
