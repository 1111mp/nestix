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

type benchmarkTraceKey struct{}

// Explicit isolates framework forwarding. Value separately includes business
// context.WithValue allocation. Pass is measured by BenchmarkInterceptorChain.
func BenchmarkContextInterceptorChain(b *testing.B) {
	for _, mode := range []string{"Explicit", "Value", "Filtered"} {
		for _, count := range []int{1, 4, 8} {
			for _, parallel := range []bool{false, true} {
				b.Run(fmt.Sprintf("%s/Layers=%d/Parallel=%v", mode, count, parallel), func(b *testing.B) {
					r := route.Of("/probe", func(context.Context, struct{}) (string, error) { return "ok", nil })
					for range count {
						r.Interceptors = append(r.Interceptors, func(ctx context.Context, next route.Next) (any, error) {
							if mode == "Value" {
								ctx = context.WithValue(ctx, benchmarkTraceKey{}, "value")
							}
							return next(ctx)
						})
					}
					if mode == "Filtered" {
						r.Filters = []route.ExceptionFilter{route.Catch[error](func(context.Context, error) *route.Error { return &route.Error{Status: 500, Code: "FILTERED"} })}
					}
					h, err := Build("", []route.Route{r})
					if err != nil {
						b.Fatal(err)
					}
					b.ReportAllocs()
					b.ResetTimer()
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
}
