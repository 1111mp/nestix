package runtime

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

type scopeBenchmarkValue struct{ depth int }

// Isolate DI storage and invocation costs. Direct models generated typed calls;
// reflection models the fallback. Includes the cache reuse boundary at 8/9.
func BenchmarkRequestScopeDepth(b *testing.B) {
	for _, direct := range []bool{false, true} {
		for _, depth := range []int{1, 4, 8, 9, 16, 64} {
			b.Run(fmt.Sprintf("Direct=%v/Nodes=%d", direct, depth), func(b *testing.B) {
				g := requestGraph{}
				for i := range depth {
					n := Node{Request: true, New: func() *scopeBenchmarkValue { return &scopeBenchmarkValue{1} }}
					if direct {
						n.Direct = func(fn any, _ [4]any) any { return fn.(func() *scopeBenchmarkValue)() }
					}
					if i > 0 {
						n.Inputs = []int{i - 1}
						n.New = func(v *scopeBenchmarkValue) *scopeBenchmarkValue { return &scopeBenchmarkValue{v.depth + 1} }
						if direct {
							n.Direct = func(fn any, deps [4]any) any {
								return fn.(func(*scopeBenchmarkValue) *scopeBenchmarkValue)(deps[0].(*scopeBenchmarkValue))
							}
						}
					}
					g.nodes = append(g.nodes, n)
				}
				ref := scopedRef{depth - 1}
				parent := b.Context()
				b.ReportAllocs()
				for b.Loop() {
					ctx, release := g.begin(parent)
					value, err := ref.resolve(ctx)
					if err != nil || value.(*scopeBenchmarkValue).depth != depth {
						b.Fatal(value, err)
					}
					release()
				}
			})
		}
	}
}

// Measures the production Server wrapper separately from direct adapter tests.
func BenchmarkHandlerTracking(b *testing.B) {
	for _, tracked := range []bool{false, true} {
		for _, parallel := range []bool{false, true} {
			b.Run(fmt.Sprintf("Tracked=%v/Parallel=%v", tracked, parallel), func(b *testing.B) {
				s := &http.Server{Handler: http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})}
				if tracked {
					_ = trackHandlers(s)
				}
				b.ReportAllocs()
				if parallel {
					b.RunParallel(func(pb *testing.PB) {
						req := httptest.NewRequest("GET", "/", nil)
						w := httptest.NewRecorder()
						for pb.Next() {
							s.Handler.ServeHTTP(w, req)
						}
					})
					return
				}
				req := httptest.NewRequestWithContext(context.Background(), "GET", "/", nil)
				w := httptest.NewRecorder()
				for b.Loop() {
					s.Handler.ServeHTTP(w, req)
				}
			})
		}
	}
}
