package compiler

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestLayoutScopes(t *testing.T) {
	dir := fixture(t)
	for _, file := range []string{"main.go", "main_test.go", "orders/module.go"} {
		write(t, dir, file, readSource(t, filepath.Join("testdata/scopes", file)))
	}
	checkHTTPAssembly(t, dir, 1)
}

func TestScopePlan(t *testing.T) {
	local := &Constructor{request: true}
	a := &Constructor{transient: true, Inputs: []*Constructor{local}}
	b := &Constructor{transient: true, Inputs: []*Constructor{a}}
	first := &Constructor{Inputs: []*Constructor{b, b}}
	second := &Constructor{Inputs: []*Constructor{b}}
	p, err := planScopes([]*Constructor{local, a, b, first, second}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.order) != 7 || p.inputs[first][0] != p.inputs[first][1] || p.inputs[first][0] == p.inputs[second][0] {
		t.Fatal("wrong transient identity")
	}
	for _, c := range p.order {
		if !p.request[c] {
			t.Fatal("lost request lifetime")
		}
	}
	if first.Inputs[0] != b || b.Inputs[0] != a {
		t.Fatal("mutated cached constructors")
	}
}

func TestScopeDiagnostics(t *testing.T) {
	for _, tc := range []struct{ entries, want string }{
		{"Controllers:[]any{app.Transient(C{})}", "Transient requires"},
		{"Providers:[]any{app.Transient(app.RequestScoped(C{}))}", "expected package function"},
		{"Providers:[]any{app.RequestScoped(A{}),B{}}", "dependency cycle"},
	} {
		dir := fixture(t)
		write(t, dir, "main.go", `package main
import app "github.com/1111mp/nestix"
type C struct{}
type A struct{B *B `+"\x60inject:\"\"\x60"+`}
type B struct{A *A `+"\x60inject:\"\"\x60"+`}
var Root=app.Module{`+tc.entries+`}
func main(){app.New(Root)}
`)
		if _, err := Analyze(dir); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s: %v", tc.entries, err)
		}
	}
}

func TestLayoutDynamicScopes(t *testing.T) {
	dir := fixture(t)
	for _, file := range []string{"main.go", "main_test.go", "orders/module.go"} {
		src := readSource(t, filepath.Join("testdata/scopes", file))
		switch file {
		case "main.go":
			src = strings.Replace(src, "{orders.Module}", "{orders.Module, orders.ForRoot()}", 1)
		case "orders/module.go":
			src = strings.Replace(src, "app.RequestScoped(NewLocal), app.Transient(NewLog), ", "", 1)
			src += `
func ForRoot() app.Module{
 return app.Module{
 Global:true,
 Providers:[]any{app.RequestScoped(NewLocal),app.Transient(NewLog)},
 Exports:[]any{app.Export[*Local](),app.Export[*Log]()},
 }
}
`
		}
		write(t, dir, file, src)
	}
	checkHTTPAssembly(t, dir, 1)
}
