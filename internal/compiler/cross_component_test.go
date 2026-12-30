package compiler

import (
	"path/filepath"
	"strings"
	"testing"
)

const sharedComponent = `package auth
import (
 "context"
 "net/http"
 "github.com/1111mp/nestix/route"
)
type State struct{}
type Policy struct{ Trace string; S *State ` + "`inject:\"\"`" + ` }
func(p *Policy)CanActivate(ctx context.Context,h http.Header)(context.Context,error){
 p.Trace+="G";return ctx,nil
}
func(p *Policy)Intercept(ctx context.Context,next route.Next)(any,error){
 p.Trace+="I";return next()
}
func(p *Policy)Transform(context.Context,any,route.ArgumentMetadata)error{
 p.Trace+="P";return nil
}
func(p *Policy)Catch(context.Context,error)(*route.Error,bool){
 return &route.Error{Status:409,Code:p.Trace+"F"},true
}
`

func crossFixture(t *testing.T) string {
	dir := fixture(t)
	write(t, dir, "main.go", guardRoot)
	write(t, dir, "auth/auth.go", sharedComponent)
	write(t, dir, "orders/module.go", `package orders
import (
 "context"
 "errors"
 app "github.com/1111mp/nestix"
 security "shop.test/store/auth"
)
type Local = security.Policy
func NewState()*security.State{return &security.State{}}
var Module=app.Module{Providers:[]any{app.RequestScoped(NewState)},Controllers:[]any{Orders{}}}
// @Controller /orders
// @UseGuards Local
// @UseInterceptors security.Policy
// @UsePipes Local
// @UseFilters security.Policy
type Orders struct{}
// @GET /check
// @UseGuards security.Policy
// @UseInterceptors Local
// @UsePipes security.Policy
// @UseFilters Local
func (*Orders) Check(context.Context,struct{})(string,error){return "",errors.New("test")}
`)
	return dir
}

func TestCrossPackageComponents(t *testing.T) {
	dir := crossFixture(t)
	write(t, dir, "main_test.go", `package main
import(
 "net/http/httptest"
 "strings"
 "testing"
 app "github.com/1111mp/nestix"
)
func TestHTTP(t *testing.T){
 a:=app.New(Root)
 if err:=a.Listen("success");err==nil||app.Probe==nil{t.Fatal(err)}
 for range 2{
 w:=httptest.NewRecorder()
 app.Probe.ServeHTTP(w,httptest.NewRequest("GET","/orders/check",nil))
 if w.Code!=409||!strings.Contains(w.Body.String(),"GGIIPPF"){t.Fatal(w.Code,w.Body.String())}
 }
}
`)
	checkHTTPAssembly(t, dir, 1)
}

func TestCrossComponentReload(t *testing.T) {
	dir := crossFixture(t)
	var s Snapshot
	g, err := loadSnapshot(t.Context(), dir, &s)
	if err != nil {
		t.Fatal(err)
	}
	file := "auth/auth.go"
	for _, edit := range []string{"", "bad", "restore"} {
		if edit != "" {
			source := sharedComponent
			if edit == "bad" {
				source = strings.Replace(source, "S *State", "Missing *Policy", 1)
			}
			write(t, dir, file, source)
			g, err = s.reload(t.Context(), s.affected([]string{filepath.Join(dir, file)}))
			if err != nil || g == nil {
				t.Fatalf("reload: %v", err)
			}
		}
		for _, modular := range []bool{false, true} {
			_, err := g.renderFiles(nil, modular)
			if edit == "bad" {
				if err == nil || !strings.Contains(err.Error(), "Policy.Missing") {
					t.Fatalf("dependency: %v", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
		}
	}
}

// A visible factory must win even when the referenced struct is constructible.
// Reconstructing Policy implicitly would also hide the transient scope error.
func TestCrossComponentExplicitScope(t *testing.T) {
	dir := crossFixture(t)
	const file = "orders/module.go"
	src := readSource(t, filepath.Join(dir, file))
	src = strings.Replace(src, "app.RequestScoped(NewState)", "app.Transient(NewPolicy)", 1)
	write(t, dir, file, src+"\nfunc NewPolicy()*security.Policy{return &security.Policy{}}\n")
	g, err := Analyze(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, modular := range []bool{false, true} {
		if _, err := g.renderFiles(nil, modular); err == nil || !strings.Contains(err.Error(), "transient HTTP component") {
			t.Fatalf("scope: %v", err)
		}
	}
}
