package compiler

import (
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"
)

func TestRoutes(t *testing.T) {
	dir := fixture(t)
	const src = `package main
 import (
 "context"
 app "github.com/1111mp/gin-app"
 )
 // @Controller /items
 type controller struct{}
 type input struct{}
 func NewController()*controller{return nil}
 // @GET /:id
 func (*controller) Find(context.Context,input)(string,error){return "",nil}
 // @GET /search
 func (*controller) Search(context.Context,input)(string,error){return "",nil}
 // @UNKNOWN /ignored
 type Unreachable struct{}
 var Root=app.Module{Controllers:[]any{NewController}}
 func main(){app.New(Root)}
 `
	cases := []struct{ name, old, new, want string }{
		{"valid", "", "", ""},
		{"post", "@GET /search", "@POST /:id", ""},
		{"put", "@GET /search", "@PUT /:id", ""},
		{"delete", "@GET /search", "@DELETE /:id", ""},
		{"mixed", "@GET /search", "@PUT /:id\n // @DELETE /:id", "duplicate"},
		{"method", "@GET /:id", "@PATCH /:id", "unsupported annotation"},
		{"typo", "@GET /:id", "@GTE /:id", "unsupported annotation"},
		{"status", "@GET /:id", "@GET /:id 201", "unsupported annotation"},
		{"guard", "@GET", "@Guard", "unsupported annotation"},
		{"doubleSlash", "/:id", "//:id", "unsupported annotation"},
		{"wrongContext", "Find(context.Context", "Find(context.CancelFunc", "expected accessible"},
		{"pointerDTO", "Find(context.Context,input)", "Find(context.Context,*input)", "expected accessible"},
		{"path", "@GET /:id", "@GET id", "unsupported annotation"},
		{"controller", "@Controller", "@Controler", "unsupported annotation"},
		{"missing", "@Controller", "Controller", "missing @Controller"},
		{"duplicate", "@GET /:id", "@GET /:id\n // @GET /other", "duplicate @GET"},
		{"collision", "/search", "/:id", "conflicts with GET"},
		{"wildcard", "/search", "/:key/more", "conflicts with GET"},
		{"private", "Find(", "find(", "expected accessible"},
		{"input", "Find(context.Context,input)", "Find(context.Context,string)", "expected accessible"},
		{"output", "Find(context.Context,input)(string,error)", "Find(context.Context,input)(string,any)", "expected accessible"},
	}
	for _, tc := range cases {
		write(t, dir, tc.name+"/main.go", strings.Replace(src, tc.old, tc.new, 1))
	}
	const excluded = "package main\n// @POTS /bad\nfunc (*controller) Bad(){}\n"
	write(t, dir, "valid/ignored_test.go", excluded)
	write(t, dir, "valid/ignored.go", "//go:build ignore\n\n"+excluded)
	roots, err := packages.Load(&packages.Config{Dir: dir, Mode: packages.LoadSyntax, BuildFlags: []string{"-mod=readonly"}}, "./...")
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]*packages.Package{}
	for _, p := range roots {
		byName[filepath.Base(p.PkgPath)] = p
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := byName[tc.name]
			if p == nil {
				t.Fatal("missing package")
			}
			g, err := analyze(p)
			if err != nil {
				t.Fatal(err)
			}
			out, err := g.render()
			if tc.want != "" {
				if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "main.go:") {
					t.Fatalf("want %s with position, got %v", tc.want, err)
				}
				if tc.want == "conflicts with GET" {
					hint := "change one @GET path"
					if tc.name == "wildcard" {
						hint = "use the same parameter name"
					}
					if strings.Count(err.Error(), "main.go:") != 2 || !strings.Contains(err.Error(), "hint: "+hint) {
						t.Fatalf("expected both positions and a fix: %v", err)
					}
					t.Log(err)
				}
				return
			}
			if tc.want == "" && tc.name != "valid" && !strings.Contains(string(out), strings.ToUpper(tc.name)+" /items/:id") {
				t.Fatalf("missing verb: %v: %s", err, out)
			}
			if err != nil || !strings.Contains(string(out), `route.Of("/items/:id", c.Find)`) || strings.Count(string(out), "route.Of(") != 2 {
				t.Fatalf("%v: %s", err, out)
			}
		})
	}
}
