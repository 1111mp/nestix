package runtime

import (
	"context"
	"errors"
	"testing"

	"github.com/1111mp/nestix/route"
	"go.uber.org/fx"
)

func TestScopeByRoute(t *testing.T) {
	for _, kind := range []string{"guard", "pipe", "interceptor", "filter"} {
		for _, global := range []bool{false, true} {
			name := "local/"
			if global {
				name = "global/"
			}
			t.Run(name+kind, func(t *testing.T) {
				// The enhancer and controller both depend indirectly on node zero.
				component := Node{Request: true, Inputs: []int{1}, New: func(int) *scopedComponent { return &scopedComponent{} }}
				target := route.Route{Path: "/local"}
				switch kind {
				case "guard":
					component.GlobalGuard = global
					if !global {
						target.GuardNodes = []int{2}
					}
				case "pipe":
					component.GlobalPipe = global
					if !global {
						target.PipeNodes = []int{2}
					}
				case "interceptor":
					component.GlobalInterceptor = global
					if !global {
						target.InterceptorNodes = []int{2}
					}
				case "filter":
					component.GlobalFilter = global
					if !global {
						target.FilterNodes = []int{2}
					}
				}
				var resolve func(context.Context) (any, error)
				nodes := []Node{
					{Request: true, New: func(ctx context.Context) context.Context { return ctx }},
					{Request: true, Inputs: []int{0}, New: func(ctx context.Context) int {
						if ctx.Err() != nil {
							return 1
						}
						return 0
					}},
					component,
					{Request: true, Inputs: []int{1}, New: func(n int) int { return n }, Routes: func(v any) []route.Route {
						resolve = v.(func(context.Context) (any, error))
						return []route.Route{{Path: "/controller"}, {Path: "/other"}}
					}},
					{New: func() string { return "" }, Routes: func(any) []route.Route { return []route.Route{target, {Path: "/plain"}} }},
				}
				var routes []route.Route
				var guards []route.Guard
				var filters []route.ExceptionFilter
				var interceptors []route.Interceptor
				opt, err := Assembly(nodes, &routes, nil, &guards, &filters, &interceptors)
				if err != nil {
					t.Fatal(err)
				}
				if err := fx.New(fx.NopLogger, opt).Err(); err != nil {
					t.Fatal(err)
				}
				if len(routes) != 4 {
					t.Fatal(len(routes))
				}
				for _, r := range routes {
					want := global || r.Path != "/plain"
					if (r.BeginScope != nil) != want {
						t.Fatalf("%s: want scope %v", r.Path, want)
					}
					if !want {
						continue
					}
					parent, cancel := context.WithCancel(t.Context())
					ctx, release := r.BeginScope(parent)
					cancel()
					ref := scopedRef{2}
					if r.Path == "/controller" || r.Path == "/other" {
						if got, err := resolve(ctx); err != nil || got != 1 {
							t.Fatal(got, err)
						}
					} else {
						if !global {
							guards, filters, interceptors = r.Guards, r.Filters, r.Interceptors
						}
						switch kind {
						case "guard":
							_, err = guards[0].CanActivate(ctx, nil)
						case "pipe":
							err = r.Pipes[0].Transform(ctx, nil, route.ArgumentMetadata{})
						case "interceptor":
							_, err = interceptors[0](ctx, func(...context.Context) (any, error) { return nil, nil })
						case "filter":
							filters[0].Catch(ctx, errors.New("probe"))
						}
						if err != nil {
							t.Fatal(err)
						}
						got, err := ref.resolve(ctx)
						if err != nil || got.(*scopedComponent).calls != 1 {
							t.Fatal(got, err)
						}
					}
					release()
					if _, err := ref.resolve(ctx); err == nil {
						t.Fatal("scope survived release")
					}
				}
			})
		}
	}
}
