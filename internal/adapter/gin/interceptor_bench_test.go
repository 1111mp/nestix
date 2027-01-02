package gin

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/1111mp/nestix/route"
	g "github.com/gin-gonic/gin"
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

// Measure optional middleware recovery separately from Interceptor execution.
// Layers=0 verifies that an unused global Filter does not activate the boundary.
func BenchmarkMiddlewareRecovery(b *testing.B) {
	for _, globalFilter := range []bool{false, true} {
		for _, layers := range []int{0, 1, 4, 8} {
			for _, parallel := range []bool{false, true} {
				b.Run(fmt.Sprintf("GlobalFilter=%v/Layers=%d/Parallel=%v", globalFilter, layers, parallel), func(b *testing.B) {
					mw := Middleware{}
					if globalFilter {
						mw.Filters = []route.ExceptionFilter{route.Catch[error](func(context.Context, error) *route.Error { return &route.Error{Status: 500, Code: "FAILED"} })}
					}
					for range layers {
						mw.Global = append(mw.Global, func(c *g.Context) { c.Next() })
					}
					h, err := BuildWithMapper("", []route.Route{route.Of("/probe", func(context.Context, struct{}) (string, error) { return "ok", nil })}, nil, mw)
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

// Keep unknown-route overhead separate from matched endpoint performance.
func BenchmarkNotFound(b *testing.B) {
	for _, filtered := range []bool{false, true} {
		for _, parallel := range []bool{false, true} {
			b.Run(fmt.Sprintf("Filter=%v/Parallel=%v", filtered, parallel), func(b *testing.B) {
				mw := Middleware{}
				if filtered {
					mw.Filters = []route.ExceptionFilter{route.Catch[route.NotFoundError](func(context.Context, route.NotFoundError) *route.Error {
						return &route.Error{Status: 404, Code: "NOT_FOUND"}
					})}
				}
				h, err := BuildWithMapper("", nil, nil, mw)
				if err != nil {
					b.Fatal(err)
				}
				b.ReportAllocs()
				b.ResetTimer()
				if parallel {
					b.RunParallel(func(pb *testing.PB) {
						req := httptest.NewRequest("GET", "/missing", nil)
						w := &discardResponse{header: make(http.Header)}
						for pb.Next() {
							clear(w.header)
							h.ServeHTTP(w, req)
						}
					})
					return
				}
				req := httptest.NewRequest("GET", "/missing", nil)
				w := &discardResponse{header: make(http.Header)}
				for b.Loop() {
					clear(w.header)
					h.ServeHTTP(w, req)
				}
			})
		}
	}
}
