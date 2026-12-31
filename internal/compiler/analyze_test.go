package compiler

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"
)

func write(t testing.TB, dir, file, src string) {
	t.Helper()
	path := filepath.Join(dir, file)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(src), 0644); err != nil {
		t.Fatal(err)
	}
}

// Batch-load the synthetic packages in one type universe. Only these compiler
// unit tests use a temporary replacement to avoid a network or proxy dependency.
func fixture(t testing.TB) string {
	t.Helper()
	t.Setenv("GOWORK", "off")
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for _, file := range []string{"go.mod", "go.sum"} {
		data, err := os.ReadFile(filepath.Join(root, file))
		if err != nil {
			t.Fatal(err)
		}
		src := string(data)
		if file == "go.mod" {
			src = strings.Replace(src, "module "+framework, "module shop.test/store", 1)
			src += "\nrequire " + framework + " v0.0.0\nreplace " + framework + " => " + strconv.Quote(filepath.ToSlash(root)) + "\n"
		}
		write(t, dir, file, src)
	}
	return dir
}

type fixtureEntries map[string]*packages.Package

// Load each table in one go/packages call. Each case has its own entry
// package, so analyze only visits the declarations reachable from that case.
func loadEntries(t *testing.T, dir string) fixtureEntries {
	t.Helper()
	roots, err := packages.Load(&packages.Config{Context: t.Context(), Dir: dir, Mode: packages.LoadSyntax, BuildFlags: []string{"-mod=readonly", "-trimpath"}}, "./...")
	if err != nil {
		t.Fatal(err)
	}
	entries := make(fixtureEntries)
	for _, p := range roots {
		if p.Name == "main" {
			entries[strings.TrimPrefix(p.PkgPath, "shop.test/store/")] = p
		}
	}
	return entries
}

func caseName(i int) string { return "case" + strconv.Itoa(i) }

func (entries fixtureEntries) analyzeCase(t *testing.T, i int) (*Graph, error) {
	t.Helper()
	entry := entries[caseName(i)]
	if entry == nil {
		t.Fatalf("missing entry for case %d", i)
	}
	return analyze(entry)
}

const prelude = `package main
import app "github.com/1111mp/nestix"
type Lookup interface{Find()}
type Alias = Lookup
type Other interface{Find()}
type service struct{}
func (*service)Find(){}
type second struct{service}
func NewService()*service{panic("must not execute")}
func NewSecond()*second{return nil}
func Controller(s Lookup)*int{return nil}
func Factory()app.Module{return app.Module{}}
var Users=app.Module{Providers:[]any{NewService},Exports:[]any{app.Export[Lookup]()}}
var Hidden=app.Module{Providers:[]any{NewService}}
var Middle=app.Module{Imports:[]app.Module{Users}}
`

func TestModuleGraph(t *testing.T) {
	dir := fixture(t)
	cases := []struct{ name, src, want string }{
		{"direct", `var Root=app.Module{Imports:[]app.Module{Users,Users},Controllers:[]any{Controller}}`, ""},
		{"local", `var Root=app.Module{Providers:[]any{NewService},Controllers:[]any{Controller}}`, ""},
		{"alias", `func Use(Alias)*int{return nil}
 var Root=app.Module{Imports:[]app.Module{Users},Controllers:[]any{Use}}`, ""},
		{"unreachable", `var Bad=Factory()
 var Root=app.Module{}`, ""},
		{"missing", `var Root=app.Module{Controllers:[]any{Controller}}`, "[generation]|Root.Controller|argument[0]|Lookup|missing provider|hint: |register a local implementation"},
		{"hidden", `var Root=app.Module{Imports:[]app.Module{Hidden},Controllers:[]any{Controller}}`, "Root.Controller|argument[0]|Lookup|missing provider|hint: |not exported|Hidden.Exports"},
		{"indirect", `var Root=app.Module{Imports:[]app.Module{Middle},Controllers:[]any{Controller}}`, "Root.Controller|argument[0]|Lookup|missing provider|not imported|Users directly to"},
		{"duplicate", `var Root=app.Module{Providers:[]any{NewService,NewService}}`, "Root.NewService|duplicate registration|service|keep a single registration"},
		{"ancestor", `var Child=app.Module{Controllers:[]any{Controller}}
 var Root=app.Module{Imports:[]app.Module{Child},Providers:[]any{NewService},Exports:[]any{app.Export[Lookup]()}}`, "Child.Controller|Lookup|outside scope|separate static module"},
		{"concrete", `func Use(*service)*int{return nil}
 var Root=app.Module{Imports:[]app.Module{Users},Controllers:[]any{Use}}`, "Use|service|missing provider|hint: |use an exported interface"},
		{"structural", `func Use(Other)*int{return nil}
 var Root=app.Module{Imports:[]app.Module{Users},Controllers:[]any{Use}}`, "Use|Other|missing provider"},
		{"reexport", `var Root=app.Module{Imports:[]app.Module{Users},Exports:[]any{app.Export[Lookup]()}}`, "Export|Lookup|missing provider|hint: |register a local implementation"},
		{"ambiguous", `var Root=app.Module{Providers:[]any{NewService,NewSecond},Exports:[]any{app.Export[Lookup]()}}`, "Export|ambiguous|NewService|NewSecond|hint: |keep one matching provider"},
		{"twoimports", `var More=app.Module{Providers:[]any{NewSecond},Exports:[]any{app.Export[Lookup]()}}
 var Root=app.Module{Imports:[]app.Module{Users,More},Controllers:[]any{Controller}}`, "Controller|ambiguous|NewService|NewSecond"},
		{"collision", `var Root=app.Module{Imports:[]app.Module{Users},Providers:[]any{NewSecond},Controllers:[]any{Controller}}`, "Root.Controller|argument[0]|Lookup|ambiguous providers|Users.NewService|Root.NewSecond|keep one matching provider"},
		{"self", `func Self(Lookup)*service{return nil}
 var Root=app.Module{Providers:[]any{Self}}`, "dependency cycle|Self|Lookup"},
		{"cycle", `func A(*second)*service{return nil}
 func B(*service)*second{return nil}
 var Root=app.Module{Providers:[]any{A,B}}`, "dependency cycle|Root.A|argument[0]|Root.B|second|service|hint: |remove a dependency"},
		{"cross", `var Root=app.Module{Imports:[]app.Module{B}}
 var B=app.Module{Imports:[]app.Module{Root}}`, "initialization cycle|Root|B|hint: |break the initialization chain"},
		{"dynamic", `var Root=Factory()`, "Root|direct reference"},
		{"copy", `var Copy=Users
 var Root=app.Module{Imports:[]app.Module{Copy}}`, "Root|Copy|direct reference"},
		{"rootcopy", `var Root=Users`, "Root|direct reference"},
		{"importcall", `var Root=app.Module{Imports:[]app.Module{Factory()}}`, "Root|direct reference"},
		{"mutation", `var Root=app.Module{Imports:[]app.Module{Users}}
 func init(){Users.Providers[0]=NewSecond}`, "Root|Users|dynamic module modification"},
		{"clear", `var Root=app.Module{Imports:[]app.Module{Users}}
 func init(){clear(Users.Providers)}`, "Users|dynamic module modification"},
		{"badexport", `var Root=app.Module{Exports:[]any{app.Export[*service]()}}`, "Root|Export[Interface]"},
		{"signature", `func Bad()(*service,bool){return nil,false}
 var Root=app.Module{Providers:[]any{Bad}}`, "Root|Bad|(T, error)"},
		{"controllererror", `func Bad()(*service,error){return nil,nil}
 var Root=app.Module{Controllers:[]any{Bad}}`, "Root|Controllers|Bad|one result"},
		{"extraresult", `func Bad()(*service,int,error){return nil,0,nil}
 var Root=app.Module{Providers:[]any{Bad}}`, "Root|Providers|Bad|(T, error)"},
		{"erroralias", `type Err = error
 func Good()(*service,Err){return nil,nil}
 var Root=app.Module{Providers:[]any{Good},Controllers:[]any{Controller}}`, ""},
		{"nonfunc", `var Root=app.Module{Controllers:[]any{42}}`, "Root|Controllers|package function"},
	}
	for _, tc := range cases {
		write(t, dir, tc.name+"/main.go", prelude+tc.src+"\nfunc main(){app.New(Root)}\n")
	}
	byName := loadEntries(t, dir)
	at := regexp.MustCompile(`main\.go:[0-9]+:[0-9]+`)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := byName[tc.name]
			if p == nil {
				t.Fatal("missing test package")
			}
			g, err := analyze(p)
			if tc.want == "" {
				if err != nil {
					t.Fatal(err)
				}
				if tc.name == "unreachable" {
					if len(g.Modules) != 1 || len(g.Order) != 0 {
						t.Fatal("included unreachable declaration")
					}
					return
				}
				if len(g.Order) != 2 || g.Order[1].Inputs[0] != g.Order[0] || len(g.Root.Imports) > 1 {
					t.Fatal("inconsistent provider graph")
				}
				return
			}
			if err == nil || g != nil || !at.MatchString(err.Error()) {
				t.Fatalf("expected source diagnostic, got %v", err)
			}
			t.Log(err)
			if tc.name != "cross" && !strings.Contains(err.Error(), " -> ") {
				t.Fatal("missing chain")
			}
			for _, part := range strings.Split(tc.want, "|") {
				if !strings.Contains(err.Error(), part) {
					t.Errorf("missing %q", part)
				}
			}
		})
	}
}

func TestDiamond(t *testing.T) {
	dir := fixture(t)
	write(t, dir, "shared/module.go", `package shared
 import g "github.com/1111mp/nestix"
 type Lookup interface{ Find() }
 type service struct{}
 func (*service)Find(){}
 func New()*service{return nil}
 var Module=g.Module{Providers:[]any{New},Exports:[]any{g.Export[Lookup]()}}`)
	for _, branch := range []string{"left", "right"} {
		write(t, dir, branch+"/module.go", `package branch
 import g "github.com/1111mp/nestix"
 import "shop.test/store/shared"
 type Service struct{}
 func New(shared.Lookup)*Service{return nil}
 var Module=g.Module{Imports:[]g.Module{shared.Module,shared.Module},Providers:[]any{New}}`)
	}
	write(t, dir, "main.go", `package main
 import g "github.com/1111mp/nestix"
 import a "shop.test/store/left"
 import b "shop.test/store/right"
 var Root=g.Module{Imports:[]g.Module{a.Module,b.Module,a.Module}}
 func main(){g.New(Root)}`)
	g, err := Analyze(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Modules) != 4 || len(g.Root.Imports) != 2 || len(g.Order) != 3 {
		t.Fatalf("unexpected diamond: %+v", g)
	}
	left, right := g.Root.Imports[0], g.Root.Imports[1]
	if left.ID != "shop.test/store/left.Module" || right.ID != "shop.test/store/right.Module" || left.Imports[0] != right.Imports[0] || len(left.Imports) != 1 || len(right.Imports) != 1 {
		t.Fatal("wrong module identity")
	}
	for i, m := range g.Root.Imports {
		if m.Providers[0] != g.Order[i+1] || m.Providers[0].Inputs[0] != g.Order[0] {
			t.Fatal("wrong provider identity or order")
		}
	}

	// A shared ancestor cannot inject a service exported only by the leaf.
	write(t, dir, "bad.go", `package main
 import "shop.test/store/shared"
 func Use(shared.Lookup)*int{return nil}`)
	main, err := os.ReadFile(filepath.Join(dir, "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	write(t, dir, "main.go", strings.Replace(string(main), "Root=g.Module{", "Root=g.Module{Controllers:[]any{Use},", 1))
	if _, err := Analyze(dir); err == nil || !strings.Contains(err.Error(), "bad.go:3:") || !strings.Contains(err.Error(), "Root.Use") || !strings.Contains(err.Error(), " -> shop.test/store/shared.Lookup: missing provider") {
		t.Fatalf("expected indirect visibility failure, got %v", err)
	}
}

// A side-effect import can mutate a module without importing nestix. A
// controller's defining package can also be independent of the framework.
func TestSelectiveLoad(t *testing.T) {
	dir := fixture(t)
	write(t, dir, "main.go", `package main
import app "github.com/1111mp/nestix"
import "shop.test/store/features"
import _ "shop.test/store/hooks"
func main(){ app.New(features.Module) }`)
	write(t, dir, "hooks/hooks.go", `package hooks
import "shop.test/store/features"
func init(){ features.Module.Controllers = nil }`)
	const feature = `package features
import app "github.com/1111mp/nestix"
var Module = app.Module{}`
	write(t, dir, "features/module.go", feature)
	if _, err := Analyze(dir); err == nil || !strings.Contains(err.Error(), "hooks.go:3:") || !strings.Contains(err.Error(), "dynamic module modification") {
		t.Fatalf("indirect mutation: %v", err)
	}
	write(t, dir, "hooks/hooks.go", "package hooks")
	g, err := Analyze(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Root.Package.Imports[framework].Syntax) != 0 {
		t.Fatal("loaded framework syntax for a simple module")
	}
	write(t, dir, "features/module.go", `package features
import app "github.com/1111mp/nestix"
import "shop.test/store/api"
var Module = app.Module{Controllers: []any{api.New}}`)
	const api = `package api
import "context"
// @Controller /split
type Controller struct{}
func New() *Controller { return nil }
// @GET /data
func (*Controller) Data(context.Context, struct{})(string,error){return "",nil}`
	write(t, dir, "api/controller.go", api)
	g, err = Analyze(dir)
	if err != nil {
		t.Fatal(err)
	}
	src, err := g.render()
	if err != nil || !strings.Contains(string(src), `"/split/data"`) {
		t.Fatalf("split controller: %v %s", err, src)
	}
	write(t, dir, "api/controller.go", api+"\nfunc invalid(){ _ = undefinedName }")
	if _, err := Analyze(dir); err == nil || !strings.Contains(err.Error(), "controller.go:8:") || !strings.Contains(err.Error(), "undefinedName") {
		t.Fatalf("dependency diagnostics: %v", err)
	}
}

func TestExternalConstructorDiagnostic(t *testing.T) {
	dir := fixture(t)
	write(t, dir, "main.go", `package main
import app "github.com/1111mp/nestix"
import "shop.test/store/services"
var Root = app.Module{Providers: []any{services.New}}
func main(){ app.New(Root) }`)
	write(t, dir, "services/service.go", `package services
type Service struct{}
func New(missing string) *Service {return nil}`)
	_, err := Analyze(dir)
	if err == nil || !strings.Contains(err.Error(), "service.go:3:10:") || !strings.Contains(err.Error(), "missing provider") {
		t.Fatalf("expected source location for external constructor: %v", err)
	}
}

func TestMarkers(t *testing.T) {
	dir := fixture(t)
	const base = prelude + "type Service struct{ Dep Lookup `inject:\"\"`; Last Lookup }\n" + `
type Renamed = Service
type Generic[T any] struct{}
type List []int
func Custom()*Service{return &Service{}}
`
	cases := []struct{ name, decl, want string }{
		{"private", "type Bad struct{ dep Lookup `inject:\"\"` }", "Bad.dep|exported"},
		{"embedded", "type Bad struct{ Lookup `inject:\"\"` }", "Bad.Lookup|non-embedded"},
		{"value", "type Bad struct{ Dep Lookup `inject:\"other\"` }", "Bad.Dep|empty tag"},
		{"alias", "Renamed{}", "no aliases"},
		{"generic", "Generic[int]{}", "non-generic"},
		{"unexported", "service{}", "exported"},
		{"pointer", "&Service{}", "T{}"},
		{"initialized", "Service{Last:nil}", "empty struct"},
		{"foreign", "app.Module{}", "local exported"},
		{"slice", "List{}", "struct marker"},
		{"duplicate", "Service{},Service{}", "duplicate registration|Root.Service|hint: |keep a single registration"},
		{"mixed", "Custom,Service{}", "duplicate registration|Root.Custom"},
		{"role", "Service{}},Controllers:[]any{Service{}", "Controllers|duplicate registration|Root.Service"},
		{"missing", "Service{}", "Service.Dep|Lookup|missing provider|hint: |register a local implementation"},
		{"hidden", "Service{}},Imports:[]app.Module{Hidden", "Service.Dep|missing provider|hint: |not exported|Hidden.Exports"},
		{"transitive", "Service{}},Imports:[]app.Module{Middle", "Service.Dep|missing provider"},
		{"ambiguous", "Service{},NewService,NewSecond", "Service.Dep|ambiguous|NewService|NewSecond|hint: |keep one matching provider"},
		{"cycle", "type Bad struct{ Self *Bad `inject:\"\"` }", "dependency cycle|Bad.Self|Root.Bad|hint: |remove a dependency"},
	}
	for _, tc := range cases {
		src := base
		decl := tc.decl
		if strings.HasPrefix(decl, "type ") {
			src += decl + "\n"
			decl = "Bad{}"
		}
		write(t, dir, tc.name+"/main.go", src+"var Root=app.Module{Providers:[]any{"+decl+"}}\nfunc main(){app.New(Root)}")
	}
	byName := loadEntries(t, dir)
	pos := regexp.MustCompile(`main\.go:\d+:\d+`)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := byName[tc.name]
			if p == nil || p.IllTyped {
				t.Fatalf("invalid fixture: %v", p)
			}
			_, err := analyze(p)
			if err == nil || !pos.MatchString(err.Error()) || !strings.Contains(err.Error(), "Root") {
				t.Fatalf("expected positioned module diagnostic: %v", err)
			}
			for _, part := range strings.Split(tc.want, "|") {
				if !strings.Contains(err.Error(), part) {
					t.Errorf("missing %q in %v", part, err)
				}
			}
			if strings.Contains(tc.want, "duplicate") && len(pos.FindAllString(err.Error(), -1)) != 2 {
				t.Errorf("expected both positions: %v", err)
			}
			t.Log(err)
		})
	}
}
