package compiler

import (
	"fmt"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"
)

func TestDICandidates(t *testing.T) {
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
		for _, reversed := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/reversed=%t", tc.name, reversed), func(t *testing.T) {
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
				// Candidate ordering only depends on the entry package.
				roots, err := packages.Load(&packages.Config{Dir: dir, Mode: packages.LoadSyntax}, ".")
				if err != nil || len(roots) != 1 {
					t.Fatalf("load entry: %v (%d packages)", err, len(roots))
				}
				_, err = analyze(roots[0])
				want := "hint: multiple candidate modules: shop.test/store." + tc.want + "; check which module should provide shop.test/store.Lookup and avoid circular imports"
				if err == nil || !strings.HasSuffix(err.Error(), want) || strings.Contains(err.Error(), "add ") {
					t.Fatalf("want neutral, sorted hint %q, got %v", want, err)
				}
			})
		}
	}
}

func TestDIConsumerOwnedInterface(t *testing.T) {
	const products = `package products
import app "github.com/1111mp/nestix"
type Stock interface{ Reserve() }
type Inventory struct{}
func (*Inventory) Reserve(){}
var Module = app.Module{Providers:[]any{Inventory{}}, Exports:[]any{app.Export[%s]()}}
`
	const orders = `package orders
import (
 app "github.com/1111mp/nestix"
 "shop.test/store/products"
)
type Stock %s
type SQLite struct { Inventory Stock ` + "`inject:\"\"`" + ` }
var Module = app.Module{Imports:[]app.Module{products.Module}, Providers:[]any{SQLite{}}}
`

	dir := fixture(t)
	write(t, dir, "main.go", `package main
import (
 app "github.com/1111mp/nestix"
 "shop.test/store/orders"
)
func main(){app.New(orders.Module)}
`)
	write(t, dir, "orders/orders.go", fmt.Sprintf(orders, "interface{ Reserve() }"))
	for _, export := range []string{"*Inventory", "Stock"} {
		write(t, dir, "products/products.go", fmt.Sprintf(products, export))
		_, err := Analyze(dir)
		const want = "not exported: shop.test/store/orders.Module requires shop.test/store/orders.Stock; use an interface defined in shop.test/store/products or a shared package, export it in shop.test/store/products.Module.Exports and inject that exact type"
		if err == nil || !strings.Contains(err.Error(), "SQLite.Inventory") || !strings.HasSuffix(err.Error(), want) {
			t.Fatalf("export %s: %v", export, err)
		}
	}
	write(t, dir, "orders/orders.go", fmt.Sprintf(orders, "= products.Stock"))
	if _, err := Analyze(dir); err != nil {
		t.Fatalf("injecting the exact exported interface via alias: %v", err)
	}
}
