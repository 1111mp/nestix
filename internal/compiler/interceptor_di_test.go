package compiler

import (
	"strings"
	"testing"
)

func TestInterceptorSnapshot(t *testing.T) {
	checkComponentSnapshot(t, "Interceptor")
}

func TestInterceptorDiagnostics(t *testing.T) {
	dir := authFixture(t)
	cases := []struct{ ref, provider, want string }{
		{"auth.Hidden", "", "missing or invisible"},
		{"Local", "", "Local.Dep"},
		{"Tenant", "", "does not implement route.HTTPInterceptor"},
		{"Tenant,", "", "invalid @UseInterceptors"},
		{"Tenant", "app.GlobalInterceptor(Wrong{}),", "GlobalInterceptor:"},
		{"Tenant", "app.GlobalInterceptor(Local{}),", "Local.Dep"},
	}
	for i, tc := range cases {
		src := strings.NewReplacer("COMMON", "// @UseInterceptors "+tc.ref, "METHOD", "//", "Wrong{}},Controllers", tc.provider+"},Controllers", `"net/http"`, `"net/http"; "github.com/1111mp/nestix/route"`).Replace(guardModule) + `
type Local struct{ Dep *auth.Hidden ` + "`inject:\"\"`" + `}
func (*Local) Intercept(context.Context,route.Next)(any,error){return nil,nil}
`
		writeOrderCase(t, dir, i, src)
	}
	entries := loadEntries(t, dir)
	for i, tc := range cases {
		g, err := entries.analyzeCase(t, i)
		for _, modular := range []bool{false, true} {
			result := err
			if result == nil {
				_, result = g.renderFiles(nil, modular)
			}
			if result == nil || !strings.Contains(result.Error(), tc.want) || tc.want == "Local.Dep" && !strings.Contains(result.Error(), "missing provider") {
				t.Fatalf("%s %s modular=%v: want %q got %v", tc.ref, tc.provider, modular, tc.want, result)
			}
		}
	}
}

// Exercise generated providers, annotation ordering and request DI through the
// public application lifecycle in both supported layouts.
func TestGeneratedInterceptorContext(t *testing.T) {
	dir := fixture(t)
	write(t, dir, "main.go", guardRoot)
	write(t, dir, "orders/module.go", `package orders
import (
 "context"
 "net/http"
 app "github.com/1111mp/nestix"
 "github.com/1111mp/nestix/route"
)
type TraceKey struct{}
func Trace(ctx context.Context)string{v,_:=ctx.Value(TraceKey{}).(string);return v}
type Early struct{Trace string}
type Late struct{Trace string}
var EarlyCalls,LateCalls int
func NewEarly(ctx context.Context)*Early{EarlyCalls++;return &Early{Trace(ctx)}}
func NewLate(ctx context.Context)*Late{LateCalls++;return &Late{Trace(ctx)}}
type Before struct{Early *Early `+"`inject:\"\"`"+`}
func (*Before)CanActivate(ctx context.Context,_ http.Header)(context.Context,error){return ctx,nil}
type Stamp struct{}
func (*Stamp)Intercept(ctx context.Context,next route.Next)(any,error){return next(context.WithValue(ctx,TraceKey{},"global"))}
type Layer struct{}
func (*Layer)Intercept(ctx context.Context,next route.Next)(any,error){return next(context.WithValue(ctx,TraceKey{},Trace(ctx)+"/annotation"))}
// @Controller /context
// @UseGuards Before
// @UseInterceptors Layer
type Controller struct{Early *Early `+"`inject:\"\"`"+`;Late *Late `+"`inject:\"\"`"+`}
// @GET /probe
func(c *Controller)Probe(ctx context.Context,_ struct{})(string,error){
 if c.Early.Trace!=""||c.Late.Trace!=Trace(ctx){panic("request instance recreated or late factory lost context")}
 return c.Late.Trace,nil
}
var Module=app.Module{Providers:[]any{app.RequestScoped(NewEarly),app.RequestScoped(NewLate),Before{},app.GlobalInterceptor(Stamp{}),Layer{}},Controllers:[]any{Controller{}}}
`)
	write(t, dir, "main_test.go", `package main
import (
 "context"
 "net/http/httptest"
 "testing"
 app "github.com/1111mp/nestix"
 "github.com/1111mp/nestix/route"
 "shop.test/store/orders"
)
func TestContext(t *testing.T){
 a:=app.New(Root)
 a.UseGlobalInterceptors(func(ctx context.Context,next route.Next)(any,error){return next(context.WithValue(ctx,orders.TraceKey{},orders.Trace(ctx)+"/app"))})
 a.UseInterceptorsFor("GET","/context/probe",func(ctx context.Context,next route.Next)(any,error){return next(context.WithValue(ctx,orders.TraceKey{},orders.Trace(ctx)+"/route"))})
 h:=testHTTP(t,a)
 for range 2 {
  w:=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest("GET","/context/probe",nil))
  if w.Code!=200||w.Body.String()!=`+"`\"global/app/annotation/route\"`"+`{t.Fatal(w.Code,w.Body.String())}
 }
 if orders.EarlyCalls!=2||orders.LateCalls!=2{t.Fatal(orders.EarlyCalls,orders.LateCalls)}
}
`)
	testGenerated(t, dir)
}
