package compiler

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/1111mp/nestix/route"
)

func responseFixture(t *testing.T) string {
	t.Helper()
	dir := fixture(t)
	for _, file := range []string{"main.go", "main_test.go", "orders/module.go"} {
		write(t, dir, file, readSource(t, filepath.Join("testdata/response", file)))
	}
	return dir
}

func TestLayoutResponse(t *testing.T) {
	checkHTTPAssembly(t, responseFixture(t), 1)
}

func TestLayoutResponseCache(t *testing.T) {
	for _, tc := range []struct{ name, old, new string }{
		{"HttpCode", "@HttpCode 201", "@HttpCode 202"},
		{"Header", "@Header X-Result created", "@Header X-Result saved"},
		{"Redirect", "@Redirect /r/new 307", "@Redirect /r/next 307"},
	} {
		t.Run(tc.name, func(t *testing.T) { checkAnnotationCache(t, responseFixture, tc.old, tc.new) })
	}
}

func TestResponseDiagnostics(t *testing.T) {
	for _, s := range []string{"@HttpCode 000", "@HttpCode 404", "@HttpCode 201;@Redirect /new", "@Redirect //host", "@Redirect /%2fhost", "@Redirect /new 200", "@Header Bad: value", "@Header Content-Length 2", "@Header X-A hello;@Header x-a again", "@Header X-Test hello\rInjected: 1"} {
		var v route.Response
		var err error
		for _, line := range strings.Split(s, ";") {
			err = parseResponse(&v, strings.Fields(line), line)
			if err != nil {
				break
			}
		}
		if err == nil {
			t.Error(s)
		}
	}
}

func TestLayoutBatchedAnnotations(t *testing.T) {
	dir := responseFixture(t)
	src := readSource(t, filepath.Join(dir, "orders/module.go")) + `
// @Decorator Roles
var Roles=route.ListKey[string]("roles")
type hidden struct{}
func role(ctx context.Context) (string,error) {
 e,_:=route.ExecutionFrom(ctx)
 roles,ok:=Roles.Get(e.Reflector(),e.Handler())
 if !ok || len(roles)!=2 || roles[1]!="staff" {panic("missing roles")}
 return roles[0]+e.Handler().Method,nil
}
`
	for _, name := range []string{"First", "Second", "Third"} {
		value := "admin"
		if name == "Third" {
			value = "guest"
		}
		src += "\n// @Roles " + value + ", staff\n// @HttpCode 201\n// @Header X-Result repeated\n// @GET /" + name + "\nfunc (*Controller) " + name + "(ctx context.Context,_ hidden)(string,error){return role(ctx)}\n"
	}
	write(t, dir, "orders/module.go", src)
	write(t, dir, "main_test.go", `package main
import("testing";"net/http/httptest"; app "github.com/1111mp/nestix")
func TestRepeated(t *testing.T){
 app.New(Root).Listen("success")
 for name,role:=range map[string]string{"First":"admin","Second":"admin","Third":"guest"}{
 w:=httptest.NewRecorder()
 app.Probe.ServeHTTP(w,httptest.NewRequest("GET","/r/"+name,nil))
 if w.Code!=201||w.Header().Get("X-Result")!="repeated"||w.Body.String()!="\""+role+name+"\""{t.Fatalf("%s: %d %s",name,w.Code,w.Body)}
 }
}`)
	checkHTTPAssembly(t, dir, 1)
}
