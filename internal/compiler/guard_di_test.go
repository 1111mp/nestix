package compiler

import (
	"path/filepath"
	"strings"
	"testing"
)

// Capture each built handler before the deliberately invalid listen address.
// No production accessors, shared ports or timing assumptions.
func TestGuardDI(t *testing.T) {
	dir := fixture(t)
	app, err := filepath.Abs("../../app.go")
	if err != nil {
		t.Fatal(err)
	}
	const hook = "return a.handler(routes)"
	src := strings.Replace(readSource(t, app), hook, `h,e:=a.handler(routes); Probe=h;return h,e`, 1)
	write(t, dir, ".probe/app.go", src+"\nvar Probe http.Handler\n")
	write(t, dir, "security/module.go", `package security
import(
 "context"
 "net/http"
 app "github.com/1111mp/nestix"
)
type Options struct{Label string}
type Mark string
func (m Mark)CanActivate(ctx context.Context,h http.Header)(context.Context,error){
 h.Add("Trace",string(m));return ctx,nil
}
func marker(o Options)Mark{return Mark(o.Label)}
type Dynamic struct{O Options `+"`inject:\"\"`"+`}
func(g *Dynamic)CanActivate(ctx context.Context,h http.Header)(context.Context,error){
 return Mark(g.O.Label+"2").CanActivate(ctx,h)
}
func ForRootAsync[T any](f func(T)Options)app.Module{
 return app.Module{Providers:[]any{app.GlobalGuard(marker),f,app.GlobalGuard(Dynamic{})}}
}
`)
	write(t, dir, "main.go", `package main
import(
 "context"
 "fmt"
 "net/http"
 app "github.com/1111mp/nestix"
 cfg "github.com/1111mp/nestix/appconfig"
 "shop.test/store/security"
)
type Settings struct{Label string `+"`env:\"LABEL\"`"+`}
func options(s *Settings)security.Options{return security.Options{Label:s.Label}}
type Local struct{S *Settings `+"`inject:\"\"`"+`; Count int}
func(g *Local)CanActivate(ctx context.Context,h http.Header)(context.Context,error){
 g.Count++
 return security.Mark(fmt.Sprint(g.S.Label,g.Count)).CanActivate(ctx,h)
}
type Explicit struct{security.Mark}
func NewExplicit()*Explicit{return &Explicit{"factory"}}
func RootGuard()security.Mark{return "root"}
func SharedGuard()security.Mark{return "shared"}
// @Controller /a
// @UseGuards Local
type A struct{}
// @GET /test
// @UseGuards Explicit, Local
func(*A)Get(context.Context,struct{})(string,error){return "ok",nil}
// @Controller /b
type B struct{}
// @GET /test
// @UseGuards Local
func(*B)Get(context.Context,struct{})(string,error){return "ok",nil}
var Shared=app.Module{Providers:[]any{app.GlobalGuard(SharedGuard)}}
var One=app.Module{Imports:[]app.Module{Shared},Controllers:[]any{A{}},Providers:[]any{NewExplicit}}
var Two=app.Module{Imports:[]app.Module{Shared},Controllers:[]any{B{}}}
var Root=app.Module{Imports:[]app.Module{One,Two,security.ForRootAsync(options),cfg.ForRoot[Settings](cfg.WithoutEnvFile())},Providers:[]any{app.GlobalGuard(RootGuard)}}
func main(){app.New(Root)}
`)
	write(t, dir, "main_test.go", `package main
import(
 "testing"
 "net"
 "errors"
 "net/http"
 "net/http/httptest"
 "strings"
 app "github.com/1111mp/nestix"
 "shop.test/store/security"
)
func TestHandlers(t *testing.T){
 build:=func(label string)http.Handler{
  a:=app.New(Root)
  a.SetConfigLookup(func(k string)(string,bool){return label,k=="LABEL"})
  a.UseGlobalGuards(security.Mark("instance"))
  a.UseGuards(security.Mark("legacy"))
  var addr *net.AddrError
  if err:=a.Listen("success");!errors.As(err,&addr){t.Fatal(err)}
  return app.Probe
 }
 x,y:=build("x"),build("y")
 check:=func(h http.Handler,path,want string){
  r:=httptest.NewRequest("GET",path+"/test",nil)
  w:=httptest.NewRecorder()
  h.ServeHTTP(w,r)
  if got:=strings.Join(r.Header.Values("Trace")," ");got!=want||w.Code!=200{t.Fatalf("%s: %d %s want %s",path,w.Code,got,want)}
 }
 check(x,"/a","root x x2 shared instance legacy x1 factory x2")
 check(x,"/b","root x x2 shared instance legacy x1")
 check(y,"/a","root y y2 shared instance legacy y1 factory y2")
 check(x,"/a","root x x2 shared instance legacy x3 factory x4")
}
`)
	checkListenOverlay(t, dir, 2, map[string]string{app: filepath.Join(dir, ".probe/app.go")})
}

func TestGuardVisibilityReload(t *testing.T) {
	dir := guardFixture(t)
	const file = "auth/auth.go"
	source := strings.Replace(readSource(t, filepath.Join(dir, file)), "app.Module{Providers:", "app.Module{Global:true,Providers:", 1)
	write(t, dir, file, source)
	local := strings.NewReplacer("COMMON", "// @UseGuards Local", "METHOD", "//", "Imports:[]app.Module{auth.Module},", "", "type Wrong struct{}", `type Wrong struct{}
type Local struct{Tenant; Dep auth.Other `+"`inject:\"\"`"+`}`).Replace(guardModule)
	write(t, dir, "orders/module.go", local)
	write(t, dir, "main.go", strings.NewReplacer(`"shop.test/store/orders"`, `"shop.test/store/orders"; "shop.test/store/auth"`, "orders.Module", "orders.Module,auth.Module").Replace(guardRoot))
	var s Snapshot
	g, err := loadSnapshot(t.Context(), dir, &s)
	if err != nil || s.Entry == "" {
		t.Fatalf("snapshot: %v", err)
	}
	for _, edit := range []string{"", "main.go", file, file} {
		if edit != "" {
			if edit == file {
				source = strings.NewReplacer("Global:true", "Global:false", "Global:false", "Global:true").Replace(source)
				write(t, dir, file, source)
			}
			g, err = s.reload(t.Context(), s.affected([]string{filepath.Join(dir, edit)}))
			if err != nil || g == nil {
				t.Fatalf("reload: %v", err)
			}
		}
		for _, modular := range []bool{false, true} {
			_, err = g.renderFiles(nil, modular)
			if strings.Contains(source, "Global:false") {
				if err == nil || !strings.Contains(err.Error(), "Local.Dep") || !strings.Contains(err.Error(), "missing provider") {
					t.Fatalf("stale dependency: %v", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestGuardComponentDiagnostics(t *testing.T) {
	dir := guardFixture(t)
	const tag = "`inject:\"\"`"
	for _, tc := range []struct{ name, extra, providers, want string }{
		{"security.Cookie", "", "Cookie{},", ""},
		{"Allowed", "type Allowed = security.Cookie", "", ""},
		{"security.Hidden", "type Hidden struct{Tenant}", "Hidden{},", "missing or invisible"},
		{"auth.Cookie", "", "", "unknown qualified type"},
		{"Broken", "type Broken struct{Tenant; Dep *security.Hidden " + tag + "}", "", "missing provider"},
		{"MissingDep", "type MissingDep struct{Tenant; Dep *Wrong " + tag + "}", "", "missing provider"},
		{"Bad", "type Bad struct{};func(*Bad)CanActivate()bool{return true}", "", "does not implement"},
		{"Tenant", "", "app.GlobalGuard(Wrong{}),", "does not implement"},
		{"Tenant", "type Policy struct{Tenant; Dep *Wrong " + tag + "}", "app.GlobalGuard(Policy{}),", "missing provider"},
		{"Policy", "type Policy struct{Tenant; Dep *Cycle " + tag + "}; type Cycle struct{Back *Policy " + tag + "}", "Policy{},Cycle{},", "dependency cycle"},
	} {
		t.Run(tc.name+tc.want, func(t *testing.T) {
			src := strings.NewReplacer(`"shop.test/store/auth"`, `security "shop.test/store/auth"`, "auth.Module", "security.Module", "COMMON", "// @UseGuards "+tc.name, "METHOD", "//", "Wrong{}},Controllers", tc.providers+"},Controllers").Replace(guardModule)
			write(t, dir, "orders/module.go", src+"\n"+tc.extra+"\n")
			g, err := Analyze(dir)
			for _, modular := range []bool{false, true} {
				result := err
				if result == nil {
					_, result = g.renderFiles(nil, modular)
				}
				if (result == nil) != (tc.want == "") || result != nil && !strings.Contains(result.Error(), tc.want) {
					t.Fatalf("want %q got %v", tc.want, result)
				}
			}
		})
	}
}
