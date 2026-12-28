package compiler

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestFilterDI(t *testing.T) {
	dir := fixture(t)
	app, err := filepath.Abs("../../app.go")
	if err != nil {
		t.Fatal(err)
	}
	src := strings.Replace(readSource(t, app), "return a.handler(routes)", "h,e:=a.handler(routes); Probe=h;return h,e", 1)
	write(t, dir, ".probe/app.go", src+"\nvar Probe http.Handler\n")
	write(t, dir, "orders/module.go", `package orders
import(
 "context"
 "fmt"
 "errors"
 "net/http"
 app "github.com/1111mp/nestix"
 "github.com/1111mp/nestix/route"
)
type Fault struct{}
func (*Fault) Error()string{return "secret"}
var failure=fmt.Errorf("private: %w",&Fault{})
var Hits []string
type key struct{}
type ContextGuard struct{}
func(*ContextGuard)CanActivate(ctx context.Context,h http.Header)(context.Context,error){
 return context.WithValue(ctx,key{},h.Get("target")),nil
}
type Settings struct{Label string}
type Filter string
func(f Filter)Catch(ctx context.Context,e error)(*route.Error,bool){
 if _,ok:=errors.AsType[*Fault](e);!ok{panic("wrong cause")}
 Hits=append(Hits,string(f))
 if ctx.Value(key{})!=string(f){return nil,false}
 return &route.Error{Status:409,Code:string(f)},true
}
type Local struct{S *Settings `+"`inject:\"\"`"+`}
func(f *Local)Catch(ctx context.Context,e error)(*route.Error,bool){
 return Filter(f.S.Label).Catch(ctx,e)
}
type Explicit struct{Filter}
func NewExplicit()*Explicit{return &Explicit{"controller"}}
type Method struct{Filter}
func NewMethod()*Method{return &Method{"method"}}
func Static(s *Settings)Filter{return Filter(s.Label+"-static")}
// @Controller /orders
// @UseFilters Explicit
// @UseGuards ContextGuard
type Orders struct{}
// @GET /one
// @UseFilters Method, Local
func (*Orders)One(context.Context,struct{})(string,error){return "",failure}
// @GET /two
func (*Orders)Two(context.Context,struct{})(string,error){return "",failure}
var Module=app.Module{Providers:[]any{NewExplicit,NewMethod,app.GlobalFilter(Static)},Controllers:[]any{Orders{}}}
`)
	write(t, dir, "policy/module.go", `package policy
import (
 app "github.com/1111mp/nestix"
 "shop.test/store/orders"
)
type Options struct{Label string}
func makeFilter(o Options)orders.Filter{return orders.Filter(o.Label)}
func ForRoot(o Options)app.Module{
 return app.Module{Providers:[]any{app.Value(o),app.GlobalFilter(makeFilter)}}
}
`)
	write(t, dir, "main.go", `package main
import (
 app "github.com/1111mp/nestix"
 "shop.test/store/orders"
 "shop.test/store/policy"
)
var Label string
func settings()*orders.Settings{return &orders.Settings{Label:Label}}
var Config=app.Module{Global:true,Providers:[]any{settings},Exports:[]any{app.Export[*orders.Settings]()}}
var Root=app.Module{Imports:[]app.Module{Config,orders.Module,policy.ForRoot(policy.Options{Label:"dynamic"})}}
func main(){app.New(Root)}
`)
	write(t, dir, "main_test.go", `package main
import (
 "errors"
 "net"
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
 app "github.com/1111mp/nestix"
 "github.com/1111mp/nestix/route"
 "shop.test/store/orders"
)
func TestFilters(t *testing.T){
 build:=func(label string)http.Handler{
 Label=label
 a:=app.New(Root)
 a.UseGlobalFilters(orders.Filter("instance"),orders.Filter("last"))
 a.SetErrorMapper(func(err error)*route.Error{
 orders.Hits=append(orders.Hits,"mapper")
 return &route.Error{Status:422,Code:"mapper"}
 })
 var addr *net.AddrError
 if err:=a.Listen("success");!errors.As(err,&addr){t.Fatal(err)}
 return app.Probe
 }
 x,y:=build("x"),build("y")
 check:=func(h http.Handler,path,target,want string){
 orders.Hits=nil
 r:=httptest.NewRequest("GET","/orders/"+path,nil)
 r.Header.Set("target",target)
 w:=httptest.NewRecorder()
 h.ServeHTTP(w,r)
 status:=409
 if target=="mapper"{status=422}
 if got:=strings.Join(orders.Hits," ");got!=want||w.Code!=status||w.Body.String()!="{\"code\":\""+target+"\"}"{
 t.Fatalf("%s: %d %s hits %q want %q",target,w.Code,w.Body.String(),got,want)
 }
 }
 check(x,"one","x","x")
 check(y,"one","y","y")
 check(x,"one","method","x method")
 check(x,"one","controller","x method controller")
 check(x,"two","controller","controller")
 check(x,"one","last","x method controller last")
 check(x,"one","instance","x method controller last instance")
 check(x,"one","dynamic","x method controller last instance dynamic")
 check(x,"one","x-static","x method controller last instance dynamic x-static")
 check(x,"one","mapper","x method controller last instance dynamic x-static mapper")
}
`)
	checkListenOverlay(t, dir, 2, map[string]string{app: filepath.Join(dir, ".probe/app.go")})
}

func TestFilterDiagnostics(t *testing.T) {
	dir := guardFixture(t)
	for _, tc := range []struct{ ref, providers, want string }{
		{"Tenant", "", "does not implement route.ExceptionFilter"},
		{"Hidden", "", "missing or invisible"},
		{"Wrong,", "", "invalid @UseFilters"},
		{"Wrong", "app.GlobalFilter(Wrong{}),", "GlobalFilter:"},
	} {
		src := strings.NewReplacer("COMMON", "// @UseFilters "+tc.ref, "METHOD", "//", "Wrong{}},Controllers", tc.providers+"},Controllers").Replace(guardModule)
		write(t, dir, "orders/module.go", src)
		g, err := Analyze(dir)
		for _, modular := range []bool{false, true} {
			result := err
			if result == nil {
				_, result = g.renderFiles(nil, modular)
			}
			if result == nil || !strings.Contains(result.Error(), tc.want) {
				t.Fatalf("want %s got %v", tc.want, result)
			}
		}
	}
}

func TestFilterSnapshot(t *testing.T) {
	dir := guardFixture(t)
	const file = "orders/module.go"
	source := strings.NewReplacer("COMMON", "// @UseGuards Tenant", "METHOD", "//", `"net/http"`, `"net/http"; "github.com/1111mp/nestix/route"`).Replace(guardModule) + `
func (*Tenant) Catch(context.Context,error)(*route.Error,bool){return nil,false}
`
	write(t, dir, file, source)
	var s Snapshot
	g, err := loadSnapshot(t.Context(), dir, &s)
	if err != nil || s.Entry == "" {
		t.Fatalf("snapshot: %v", err)
	}
	if _, err := g.render(); err != nil {
		t.Fatal(err)
	}
	for _, enabled := range []bool{true, false} {
		next := source
		if enabled {
			next = strings.Replace(source, "// @POST", "// @UseFilters Tenant\n// @POST", 1)
		}
		write(t, dir, file, next)
		for _, edit := range []string{file, "main.go"} {
			delta, err := s.reload(t.Context(), s.affected([]string{filepath.Join(dir, edit)}))
			if err != nil || delta == nil {
				t.Fatalf("reload: %v", err)
			}
			for _, modular := range []bool{false, true} {
				files, err := delta.renderFiles(nil, modular)
				if err != nil {
					t.Fatal(err)
				}
				found := false
				for _, src := range files {
					found = found || strings.Contains(string(src), "WithFilterNodes(")
				}
				if found != enabled {
					t.Fatalf("stale filter after %s: %v", edit, found)
				}
			}
		}
	}
}
