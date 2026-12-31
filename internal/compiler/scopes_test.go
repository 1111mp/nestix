package compiler

import (
	"fmt"
	"strings"
	"testing"
)

func TestLayoutBatchedScopes(t *testing.T) {
	dir := fixture(t)
	write(t, dir, "main.go", guardRoot)
	module := `package orders
import ("context";app "github.com/1111mp/nestix";"github.com/1111mp/nestix/route")
type Local struct{ ID string }
func NewLocal(ctx context.Context)*Local{
 ex,_:=route.ExecutionFrom(ctx)
 return &Local{ex.Request().Header.Get("ID")}
}
// @Controller /scope
type Controller struct{ Local *Local ` + "`inject:\"\"`" + ` }
var Module=app.Module{Providers:[]any{app.RequestScoped(NewLocal)},Controllers:[]any{Controller{}}}
// @Decorator Roles
var Roles=route.ListKey[string]("roles")
`
	for i := range 10 {
		module += fmt.Sprintf(`
// @GET /extra%[1]d
// @Roles admin, staff
// @HttpCode 201
// @Header X-Result batched
func (c *Controller) Extra%[1]d(ctx context.Context, _ struct{}) (string, error) {
	ex, _ := route.ExecutionFrom(ctx)
	v, ok := Roles.Get(ex.Reflector(), ex.Handler())
	if !ok || len(v) != 2 || v[0] != "admin" || v[1] != "staff" || ex.Handler().Method != "Extra%[1]d" {
		panic("wrong handler metadata")
	}
	return c.Local.ID, nil
}
`, i)
	}
	write(t, dir, "orders/module.go", module)
	write(t, dir, "main_test.go", `package main
import (
	"fmt"
	"net/http/httptest"
	"strconv"
	"testing"
	app "github.com/1111mp/nestix"
)

func TestBatchedScopes(t *testing.T) {
	app.New(Root).Listen("success")
	for i := range 10 {
		id := fmt.Sprintf("request-%d", i)
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", fmt.Sprintf("/scope/extra%d", i), nil)
		r.Header.Set("ID", id)
		app.Probe.ServeHTTP(w, r)
		if w.Code != 201 || w.Header().Get("X-Result") != "batched" || w.Body.String() != strconv.Quote(id) {
			t.Fatal(id, w.Code, w.Body.String())
		}
	}
}
`)
	testGenerated(t, dir, true)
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
	dir := fixture(t)
	cases := []struct{ entries, want string }{
		{"Controllers:[]any{app.Transient(C{})}", "Transient requires"},
		{"Providers:[]any{app.Transient(app.RequestScoped(C{}))}", "expected package function"},
		{"Providers:[]any{app.RequestScoped(A{}),B{}}", "dependency cycle"},
	}
	for i, tc := range cases {
		write(t, dir, caseName(i)+"/main.go", `package main
import app "github.com/1111mp/nestix"
type C struct{}
type A struct{B *B `+"\x60inject:\"\"\x60"+`}
type B struct{A *A `+"\x60inject:\"\"\x60"+`}
var Root=app.Module{`+tc.entries+`}
func main(){app.New(Root)}
`)
	}
	entries := loadEntries(t, dir)
	for i, tc := range cases {
		if _, err := entries.analyzeCase(t, i); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s: %v", tc.entries, err)
		}
	}
}
