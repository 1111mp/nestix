package compiler

import (
	"bytes"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const guardRoot = `package main
import (
 app "github.com/1111mp/nestix"
 "shop.test/store/orders"
)
var Root=app.Module{Imports:[]app.Module{orders.Module}}
func main(){app.New(Root)}
`

const guardModule = `package orders
import (
 "context"
 "net/http"
 app "github.com/1111mp/nestix"
 "shop.test/store/auth"
)
type Tenant struct{}
func (*Tenant) CanActivate(ctx context.Context, _ http.Header)(context.Context,error){return ctx,nil}
type Admin struct{Tenant}
type Cookie struct{Tenant}
type Wrong struct{}
var Module=app.Module{Imports:[]app.Module{auth.Module},Providers:[]any{Tenant{},Admin{},Wrong{}},Controllers:[]any{Orders{}}}
// @Controller /orders
COMMON
type Orders struct{}
// @POST /write
METHOD
func (*Orders) Write(context.Context,struct{})(string,error){return "",nil}
`

func guardFixture(t *testing.T) string {
	dir := authFixture(t)
	write(t, dir, "main.go", guardRoot)
	return dir
}

func writeOrderCase(t *testing.T, dir string, i int, src string) {
	t.Helper()
	name := caseName(i)
	write(t, dir, name+"/main.go", strings.Replace(guardRoot, "store/orders", "store/"+name+"/orders", 1))
	write(t, dir, name+"/orders/module.go", src)
}

func authFixture(t *testing.T) string {
	dir := fixture(t)
	write(t, dir, "auth/auth.go", `package auth
import (
 "context"
 "net/http"
 app "github.com/1111mp/nestix"
 "github.com/1111mp/nestix/route"
)
type Cookie interface{route.Guard}
type Other interface{Other()}
type Hidden struct{}
func (*Hidden) Other(){}
func (*Hidden) CanActivate(ctx context.Context,_ http.Header)(context.Context,error){return ctx,nil}
var Module=app.Module{Providers:[]any{Hidden{}},Exports:[]any{app.Export[Cookie](),app.Export[Other]()}}
`)
	return dir
}

func TestGuardDiagnostics(t *testing.T) {
	dir := authFixture(t)
	cases := []struct{ name, want string }{
		{"Missing", "missing or invisible"}, {"Hidden", "missing or invisible"}, {"Wrong", "does not implement"}, {"Other", "does not implement"}, {"Cookie", "ambiguous providers"}, {"Admin,", "invalid @UseGuards"}, {"", "invalid @UseGuards"},
	}
	for i, tc := range cases {
		src := strings.NewReplacer("COMMON", "// @UseGuards "+tc.name, "METHOD", "//").Replace(guardModule)
		if tc.name == "Cookie" {
			src = strings.Replace(src, "Wrong{}", "Wrong{},Cookie{}", 1)
		}
		writeOrderCase(t, dir, i, src)
	}
	entries := loadEntries(t, dir)
	for i, tc := range cases {
		g, err := entries.analyzeCase(t, i)
		if err != nil {
			t.Fatal(err)
		}
		var first string
		for _, modular := range []bool{false, true} {
			_, err := g.renderFiles(nil, modular)
			if err == nil || !strings.Contains(err.Error(), "module.go:15:") || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "@UseGuards") {
				t.Fatalf("%q: %v", tc.name, err)
			}
			if tc.name == "Cookie" && (!strings.Contains(err.Error(), "shop.test/store/auth.Cookie") || !strings.Contains(err.Error(), "shop.test/store/"+caseName(i)+"/orders.Cookie")) {
				t.Fatal(err)
			}
			if tc.name == "Missing" && !strings.Contains(err.Error(), "type Missing = pkg.Missing") {
				t.Fatal(err)
			}
			if modular && first != err.Error() {
				t.Fatal("layout mismatch")
			}
			first = err.Error()
		}
	}
}

func TestGuardSnapshot(t *testing.T) {
	dir := guardFixture(t)
	const file = "orders/module.go"
	write(t, dir, file, strings.NewReplacer("COMMON", "//", "METHOD", "//").Replace(guardModule))
	var s Snapshot
	g, err := loadSnapshot(t.Context(), dir, &s)
	if err != nil || s.Entry == "" {
		t.Fatalf("snapshot: %v", err)
	}
	if _, err := g.render(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ common, method, ids string }{
		{"Cookie, Tenant", "", "0, 1"},
		{"Cookie, Tenant", "Admin", "0, 1, 2"},
		{"Tenant, Cookie", "Admin", "1, 0, 2"},
		{"", "Admin, Tenant", "2, 1"},
		{"", "Tenant, Admin", "1, 2"},
		{"", "", ""},
	} {
		annotation := func(names string) string {
			if names == "" {
				return "//"
			}
			return "// @UseGuards " + names
		}
		write(t, dir, file, strings.NewReplacer("COMMON", annotation(tc.common), "METHOD", annotation(tc.method)).Replace(guardModule))
		full, err := Analyze(dir)
		if err != nil {
			t.Fatal(err)
		}
		// A second edit outside orders forces restoration of its cached routes.
		for _, edit := range []string{file, "main.go"} {
			dirty := s.affected([]string{filepath.Join(dir, edit)})
			delta, err := s.reload(t.Context(), dirty)
			if err != nil || delta == nil {
				t.Fatalf("reload: %v", err)
			}
			for _, modular := range []bool{false, true} {
				want, err := full.renderFiles(nil, modular)
				if err != nil {
					t.Fatal(err)
				}
				got, err := delta.renderFiles(nil, modular)
				if err != nil || !reflect.DeepEqual(want, got) {
					t.Fatalf("delta differs %v %s: %v", tc, edit, err)
				}
				if tc.ids == "" {
					for _, src := range got {
						if bytes.Contains(src, []byte("WithGuardNodes")) {
							t.Fatal("stale chain")
						}
					}
				} else {
					pattern := "WithGuardNodes(" + tc.ids + ")"
					if modular {
						pattern = "[]int{" + tc.ids + "}"
					}
					if !bytes.Contains(got[virtual], []byte(pattern)) {
						t.Fatalf("want %s in %s", pattern, got[virtual])
					}
				}
			}
		}
	}
}
