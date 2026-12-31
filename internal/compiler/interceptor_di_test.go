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
