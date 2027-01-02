package gin

import (
	"context"
	"errors"
	"fmt"
	"github.com/1111mp/nestix/internal/launch"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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

// Empty isolates the framework from formatting; JSON/Text include encoding but
// discard output. File includes synchronous writes without fsync or log shipping.
type benchmarkFaultHandler struct{ enabled bool }

func (h benchmarkFaultHandler) Enabled(context.Context, slog.Level) bool { return h.enabled }
func (benchmarkFaultHandler) Handle(context.Context, slog.Record) error  { return nil }
func (h benchmarkFaultHandler) WithAttrs([]slog.Attr) slog.Handler       { return h }
func (h benchmarkFaultHandler) WithGroup(string) slog.Handler            { return h }

func BenchmarkHTTPErrorLogging(b *testing.B) {
	b.Setenv(launch.Marker, "")
	b.Setenv(launch.ReadyMarker, "")
	for _, scenario := range []string{"Success", "SuccessFiltered", "SuccessMiddleware", "Unhandled", "Panic", "PanicFiltered", "Encode", "Write"} {
		for _, mode := range []string{"Off", "Disabled", "Empty", "JSON", "Text", "File"} {
			if (mode == "Text" || mode == "File") && scenario != "Unhandled" && scenario != "Panic" {
				continue
			}
			for _, parallel := range []bool{false, true} {
				b.Run(fmt.Sprintf("%s/%s/Parallel=%v", scenario, mode, parallel), func(b *testing.B) {
					var logger *slog.Logger
					switch mode {
					case "Disabled":
						logger = slog.New(benchmarkFaultHandler{false})
					case "Empty":
						logger = slog.New(benchmarkFaultHandler{true})
					case "JSON":
						logger = slog.New(slog.NewJSONHandler(io.Discard, nil))
					case "Text":
						logger = slog.New(slog.NewTextHandler(io.Discard, nil))
					case "File":
						file, err := os.Create(filepath.Join(b.TempDir(), "faults.log"))
						if err != nil {
							b.Fatal(err)
						}
						b.Cleanup(func() { file.Close() })
						logger = slog.New(slog.NewJSONHandler(file, nil))
					}
					failure := errors.New("benchmark fault")
					r := route.Of("/probe", func(context.Context, struct{}) (any, error) {
						switch scenario {
						case "Unhandled":
							return nil, failure
						case "Panic", "PanicFiltered":
							panic(failure)
						case "Encode":
							return func() {}, nil
						}
						return "ok", nil
					})
					if scenario == "SuccessFiltered" || scenario == "PanicFiltered" {
						r.Filters = []route.ExceptionFilter{route.Catch[route.PanicError](func(context.Context, route.PanicError) *route.Error {
							return &route.Error{Status: 500, Code: "FILTERED"}
						})}
						r.Interceptors = []route.Interceptor{func(ctx context.Context, next route.Next) (any, error) { return next(ctx) }}
					}
					mw := Middleware{ErrorLogger: logger}
					if scenario == "SuccessMiddleware" {
						mw.Global = g.HandlersChain{func(c *g.Context) { c.Next() }}
						mw.Filters = []route.ExceptionFilter{route.Catch[route.PanicError](func(context.Context, route.PanicError) *route.Error {
							return &route.Error{Status: 500, Code: "FILTERED"}
						})}
					}
					h, err := BuildWithMapper("", []route.Route{r}, nil, mw)
					if err != nil {
						b.Fatal(err)
					}
					run := func(step func() bool) {
						req := httptest.NewRequest("GET", "/probe", nil)
						w := &discardResponse{header: make(http.Header)}
						var writer http.ResponseWriter = w
						if scenario == "Write" {
							writer = benchmarkFailedWriter{w, failure}
						}
						for step() {
							clear(w.header)
							h.ServeHTTP(writer, req)
						}
					}
					b.ReportAllocs()
					b.ResetTimer()
					if parallel {
						b.RunParallel(func(pb *testing.PB) { run(pb.Next) })
						return
					}
					run(b.Loop)
				})
			}
		}
	}
}

type benchmarkFailedWriter struct {
	*discardResponse
	failure error
}

func (w benchmarkFailedWriter) Write([]byte) (int, error) { return 0, w.failure }
