package runtime

import (
	"context"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/1111mp/nestix/internal/adapter/gin"
	"github.com/1111mp/nestix/route"
	"go.uber.org/fx"
)

// Model the node lists emitted by planScopes, including separate transient
// slots for the service and controller consuming the same provider.
func BenchmarkScope(b *testing.B) {
	type component struct{ n int }
	local := Node{Request: true, New: func(context.Context) *component { return &component{1} }}
	layer := func(dep int) Node {
		return Node{Request: true, Inputs: []int{dep}, New: func(c *component) *component { return &component{c.n + 1} }}
	}
	transient := Node{Request: true, New: func() *component { return &component{1} }}
	consumer := func(a, b int) Node {
		return Node{Request: true, Inputs: []int{a, b}, New: func(x, y *component) *component { return &component{x.n + y.n} }}
	}
	for _, tc := range []struct {
		name  string
		nodes []Node
		want  int
	}{
		{"Singleton", []Node{{New: transient.New}}, 1},
		{"Request", []Node{local}, 1},
		{"Layers", []Node{local, layer(0), layer(1), layer(2)}, 4},
		{"Transient", []Node{local, transient, consumer(0, 1), transient, consumer(2, 3)}, 3},
	} {
		b.Run(tc.name, func(b *testing.B) {
			var routes []route.Route
			var resolve func(context.Context) (any, error)
			tc.nodes[len(tc.nodes)-1].Routes = func(v any) []route.Route {
				if c, ok := v.(*component); ok {
					resolve = func(context.Context) (any, error) { return c, nil }
					return []route.Route{route.Of("/probe", func(context.Context, struct{}) (int, error) { return c.n, nil })}
				}
				resolve = v.(func(context.Context) (any, error))
				return []route.Route{route.Of("/probe", func(ctx context.Context, _ struct{}) (int, error) {
					c, err := resolve(ctx)
					if err != nil {
						return 0, err
					}
					return c.(*component).n, nil
				})}
			}
			opts, err := Assembly(tc.nodes, &routes, nil, nil, nil, nil)
			if err != nil {
				b.Fatal(err)
			}
			if err := fx.New(fx.NopLogger, opts).Err(); err != nil {
				b.Fatal(err)
			}
			b.Run("DI", func(b *testing.B) {
				begin := routes[0].BeginScope
				b.ReportAllocs()
				for b.Loop() {
					ctx := b.Context()
					var release func()
					if begin != nil {
						ctx, release = begin(ctx)
					}
					v, err := resolve(ctx)
					if err != nil || v.(*component).n != tc.want {
						b.Fatal(v, err)
					}
					if release != nil {
						release()
					}
				}
			})
			b.Run("HTTP", func(b *testing.B) {
				h, err := gin.Build("", routes)
				if err != nil {
					b.Fatal(err)
				}
				req := httptest.NewRequest("GET", "/probe", nil)
				b.ReportAllocs()
				for b.Loop() {
					w := httptest.NewRecorder()
					h.ServeHTTP(w, req)
					if w.Code != 200 || w.Body.String() != strconv.Itoa(tc.want) {
						b.Fatal(w.Code, w.Body)
					}
				}
			})
		})
	}
}
