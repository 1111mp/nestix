package compiler

import (
	"fmt"
	"strings"
	"testing"
)

// Each module has its own package and 50 GET handlers. Analyze a fresh
// graph for every sample, timing only route discovery through go/format.
func BenchmarkRenderRoutes(b *testing.B) {
	for _, n := range []int{100, 500, 1000, 5000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			dir := fixture(b)
			var imports, modules, handlers strings.Builder
			for j := range 50 {
				fmt.Fprintf(&handlers, "// @GET /r%d\nfunc(c *Controller) Get%d(context.Context,Input)(string,error){return \"ok\",nil}\n", j, j)
			}
			for i := range n / 50 {
				fmt.Fprintf(&imports, "\"shop.test/store/m%d\"\n", i)
				fmt.Fprintf(&modules, "m%d.Module,", i)
				src := fmt.Sprintf(`package m%d
import ("github.com/1111mp/nestix";"context")
var Module=nestix.Module{Controllers:[]any{Controller{}}}
// @Controller /m%d
type Controller struct{}
type Input struct{}
`, i, i)
				write(b, dir, fmt.Sprintf("m%d/mod.go", i), src+handlers.String())
			}
			write(b, dir, "main.go", fmt.Sprintf(`package main
import ("github.com/1111mp/nestix"
%s)
var AppModule=nestix.Module{Imports:[]nestix.Module{%s}}
func main(){nestix.New(AppModule)}
`, imports.String(), modules.String()))
			b.ReportAllocs()
			for b.Loop() {
				b.StopTimer()
				g, err := Analyze(dir)
				if err != nil {
					b.Fatal(err)
				}
				b.StartTimer()
				var display Display
				src, err := g.renderDev(&display)
				b.StopTimer()
				if err != nil {
					b.Fatal(err)
				}
				if len(display.Handlers) != n {
					b.Fatalf("got %d routes, want %d", len(display.Handlers), n)
				}
				b.ReportMetric(float64(len(src)), "bytes/output")
				b.StartTimer()
			}
		})
	}
}
