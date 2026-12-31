package compiler

import (
	"fmt"
	"strings"
	"testing"
)

func TestDecoratorDiagnostics(t *testing.T) {
	dir := fixture(t)
	const src = `package orders
import ("context";app "github.com/1111mp/nestix";"github.com/1111mp/nestix/route")
// @Decorator Roles
var Roles=route.ListKey[string]("roles")
// @Decorator Public
var Public=route.ScalarKey[bool]("public")
var denied=false
var Module=app.Module{Controllers:[]any{Controller{}}}
// @Controller /r
// @Roles admin
type Controller struct{}
// @GET /list
// @Roles staff, manager
// @Public false
func (*Controller) List(context.Context,struct{})(string,error){return "",nil}
`
	cases := []struct{ old, new, want string }{
		{"@Roles staff, manager", "@Roles staff,,manager", "expects comma-separated"},
		{"@Roles staff, manager", "@Roles", "expects comma-separated"},
		{"@Public false", "@Public maybe", "expects true or false"},
		{"@Decorator Public", "@Decorator Public\n// @Decorator Public", "duplicate decorator"},
		{"@Decorator Public", "@Decorator GET", "reserved annotation"},
		{"@Roles staff, manager", "@Roles staff\n// @Roles manager", "duplicate @Roles"},
		{"@Roles staff, manager", "@Roels staff", "unsupported annotation"},
		{"@GET /list", "List", "requires HTTP annotation"},
		{"var denied", "// @Decorator Level\nvar Level = route.ScalarKey[int](\"level\")\n\nvar denied", "requires ScalarKey"},
	}
	for i, tc := range cases {
		next := strings.Replace(src, tc.old, tc.new, 1)
		writeOrderCase(t, dir, i, next)
	}
	entries := loadEntries(t, dir)
	for i, tc := range cases {
		line := strings.Count(src[:strings.Index(src, tc.old)], "\n") + 1
		if tc.want == "duplicate decorator" || tc.want == "duplicate @Roles" || tc.want == "requires HTTP annotation" {
			line++
		}

		g, err := entries.analyzeCase(t, i)
		if err != nil {
			t.Fatal(err)
		}
		_, err = g.render()
		if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), fmt.Sprintf("module.go:%d:", line)) {
			t.Fatalf("%s: want %s at %d, got %v", tc.new, tc.want, line, err)
		}
		t.Log(err)
	}
}
