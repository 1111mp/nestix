package compiler

import (
	"fmt"
	"strings"
	"testing"
)

func TestLayoutDIDiagnostics(t *testing.T) {
	const consume = "Controllers:[]any{Controller}"
	for _, tc := range []struct{ name, src, want string }{
		{"missing", "var Root=app.Module{" + consume + "}", "Root.Controller|argument[0]|Lookup|missing provider|register a local implementation"},
		{"not_exported", "var Root=app.Module{Imports:[]app.Module{Hidden}," + consume + "}", "Root.Controller|argument[0]|Lookup|not exported|Hidden.Exports"},
		{"not_imported", "var Root=app.Module{Imports:[]app.Module{Middle}," + consume + "}", "Root.Controller|argument[0]|Lookup|not imported|Users directly to shop.test/store.Root.Imports"},
		{"duplicate", "var Root=app.Module{Providers:[]any{NewService,NewService}}", "Root.NewService|duplicate registration|*shop.test/store.service|keep a single registration"},
		{"ambiguous", "var Root=app.Module{Imports:[]app.Module{Users},Providers:[]any{NewSecond}," + consume + "}", "Root.Controller|argument[0]|Lookup|ambiguous providers|Users.NewService|Root.NewSecond|keep one matching provider"},
		{"cycle", `func A(*second)*service{return nil}
 func B(*service)*second{return nil}
 var Root=app.Module{Providers:[]any{A,B}}`, "dependency cycle|Root.A|argument[0]|Root.B|*shop.test/store.second|*shop.test/store.service|remove a dependency"},
		{"ancestor", "var Child=app.Module{" + consume + "}\nvar Root=app.Module{Imports:[]app.Module{Child},Providers:[]any{NewService},Exports:[]any{app.Export[Lookup]()}}", "Child.Controller|Lookup|outside scope|separate static module"},
	} {
		for _, layout := range []string{"single", "modular"} {
			t.Run(layout+"/"+tc.name, func(t *testing.T) {
				dir := fixture(t)
				write(t, dir, "main.go", prelude+tc.src+"\nfunc main(){app.New(Root)}\n")
				err := WithAssembly(t.Context(), dir, layout == "modular", nil, func(string, string) error { t.Fatal("invalid graph reached assembly callback"); return nil })
				if err == nil {
					t.Fatal("invalid graph accepted")
				}
				for _, part := range strings.Split("main.go:|[generation]|hint: |"+tc.want, "|") {
					if !strings.Contains(err.Error(), part) {
						t.Errorf("missing %q in %v", part, err)
					}
				}
				t.Log(err)
			})
		}
	}
}

func TestLayoutDICandidates(t *testing.T) {
	const consumer = "Controllers:[]any{Controller}"
	const exposed = "Providers:[]any{NewSecond},Exports:[]any{app.Export[Lookup]()}"
	const hidden = "Providers:[]any{NewService}"
	const indirect = "Imports:[]app.Module{Users}"
	for _, tc := range []struct{ name, a, b, root, want string }{
		{"hidden", hidden, hidden, consumer, "Alpha, shop.test/store.Beta"},
		{"mixed", hidden, indirect, consumer, "Alpha, shop.test/store.Users"},
		{"ancestor", consumer, indirect, exposed, "Root, shop.test/store.Users"},
		{"siblings", consumer, "Imports:[]app.Module{Users,Gamma}", "", "Gamma, shop.test/store.Users"},
	} {
		for _, layout := range []string{"single", "modular"} {
			for _, reversed := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%s/reversed=%t", layout, tc.name, reversed), func(t *testing.T) {
					dir := fixture(t)
					a := "var Alpha=app.Module{" + tc.a + "}\n"
					b := "var Beta=app.Module{" + tc.b + "}\n"
					x, y := "Alpha", "Beta"
					if reversed {
						a, b = b, a
						x, y = y, x
					}
					root := fmt.Sprintf("var Root=app.Module{Imports:[]app.Module{%s,%s},%s}", x, y, tc.root)
					write(t, dir, "main.go", prelude+"var Gamma=app.Module{"+exposed+"}\n"+a+b+root+"\nfunc main(){app.New(Root)}\n")
					err := WithAssembly(t.Context(), dir, layout == "modular", nil, func(string, string) error { t.Fatal("unexpected assembly"); return nil })
					want := "hint: multiple candidate modules: shop.test/store." + tc.want + "; check which module should provide shop.test/store.Lookup and avoid circular imports"
					if err == nil || !strings.HasSuffix(err.Error(), want) || strings.Contains(err.Error(), "add ") {
						t.Fatalf("want neutral, sorted hint %q, got %v", want, err)
					}
				})
			}
		}
	}
}
