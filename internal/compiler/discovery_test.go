package compiler

import (
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"
)

func TestDiscovery(t *testing.T) {
	dir := fixture(t)
	const src = `package main
import (
 "context"
 app "github.com/1111mp/gin-app"
)
// @Discover
var Root=app.Module{}
// @Provider
type Service struct{}
// @Controller /items
type Handler struct{ S *Service ` + "\x60inject:\"\"\x60" + ` }
func New() Handler { return Handler{} }
func Build() *Service { return nil }
// @GET /all
func (Handler) List(context.Context,struct{})(string,error){return "",nil}
func main(){app.New(Root)}
`
	cases := []struct{ name, old, new, want string }{
		{"auto", "", "", ""},
		{"manual", "Module{}", "Module{Controllers:[]any{New}}", ""},
		{"marker", "Module{}", "Module{Controllers:[]any{Handler{}}}", ""},
		{"legacy", "// @Discover", "// Docs mentioning @Discover", ""},
		{"multi", "type Service struct{}", "type Service struct{}\nvar Other app.Module", "multiple modules"},
		{"provider", "Module{}", "Module{Providers:[]any{Build}}", "duplicate registration"},
		{"explicit", "Module{}", "Module{Providers:[]any{Service{}}}", "duplicate registration"},
		{"role", "Module{}", "Module{Providers:[]any{Handler{}}}", "duplicate registration"},
		{"both", "// @Controller", "// @Provider\n// @Controller", "duplicate registration"},
		{"double", "// @Provider", "// @Provider\n// @Provider", "duplicate registration"},
		{"invalid", "@Provider", "@Provider abc", "standalone @Provider"},
		{"private", "type Service", "type ServiceX struct{}\n// @Provider\ntype hidden struct{}\ntype Service", "local exported"},
		{"generic", "type Service", "type Other[T any] struct{}\ntype Service", "non-generic"},
	}
	for _, tc := range cases {
		write(t, dir, tc.name+"/main.go", strings.Replace(src, tc.old, tc.new, 1))
	}
	roots, err := packages.Load(&packages.Config{Dir: dir, Mode: packages.LoadSyntax, BuildFlags: []string{"-mod=readonly"}}, "./...")
	if err != nil {
		t.Fatal(err)
	}
	pkgs := map[string]*packages.Package{}
	for _, p := range roots {
		pkgs[filepath.Base(p.PkgPath)] = p
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := pkgs[tc.name]
			if p == nil {
				t.Fatal("missing package")
			}
			g, err := analyze(p)
			if tc.want != "" {
				if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "main.go:") {
					t.Fatalf("want %s, got %v", tc.want, err)
				}
				if tc.want == "duplicate registration" {
					hint := "remove the explicit registration"
					if tc.name == "both" || tc.name == "double" {
						hint = "keep only one @Provider or @Controller"
					}
					if !strings.Contains(err.Error(), "hint: "+hint) {
						t.Fatalf("missing discovery hint: %v", err)
					}
				}
				if (tc.want == "duplicate registration" || tc.name == "multi") && strings.Count(err.Error(), "main.go:") != 2 {
					t.Fatalf("need both positions: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if tc.name == "legacy" {
				if len(g.Order) != 0 {
					t.Fatal("discovery enabled by prose")
				}
				return
			}
			out, err := g.render()
			if err != nil || len(g.Order) != 2 || strings.Count(string(out), "route.Of(") != 1 || !strings.Contains(string(out), `"/items/all"`) {
				t.Fatalf("%v: %s", err, out)
			}
			if (g.Root.Controllers[0].Func != nil) != (tc.name == "manual") {
				t.Fatalf("unexpected constructor: %s", out)
			}
		})
	}
}
