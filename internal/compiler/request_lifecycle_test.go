package compiler

import (
	"strings"
	"testing"
)

func TestComponentRun(t *testing.T) {
	one := []componentRef{{}}
	pair := []componentRef{{}, {}}
	chain := endpoint{guards: one, interceptors: one, filters: one}
	for _, tc := range []struct {
		name   string
		routes []endpoint
		ids    []int
		want   int
	}{
		{"empty", []endpoint{{}, {}}, nil, 1},
		{"all equal", []endpoint{chain, chain, chain}, []int{0, 1, 2, 0, 1, 2, 0, 1, 2}, 3},
		{"method addition", []endpoint{chain, chain, {guards: one, interceptors: pair, filters: one}}, []int{0, 1, 2, 0, 1, 2, 0, 1, 3, 2}, 2},
		{"same IDs different contracts", []endpoint{chain, {guards: pair, filters: one}}, []int{0, 1, 2, 0, 1, 2}, 1},
		{"different provider", []endpoint{chain, chain}, []int{0, 1, 2, 0, 1, 3}, 1},
		{"different order", []endpoint{{guards: pair}, {guards: pair}}, []int{1, 2, 2, 1}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := componentRun(tc.routes, tc.ids); got != tc.want {
				t.Fatalf("got %d routes, want %d", got, tc.want)
			}
		})
	}
}

func TestSingleRepeatedComponents(t *testing.T) {
	dir := guardFixture(t)
	src := strings.NewReplacer("COMMON", "// @UseGuards Tenant", "METHOD", "//").Replace(guardModule)
	for _, name := range []string{"A", "B", "C", "D"} {
		if name == "B" {
			src += "\n// @UseGuards Admin"
		}
		src += "\n// @GET /" + name + "\nfunc (*Orders) " + name + "(context.Context,struct{})(string,error){return \"\",nil}\n"
	}
	write(t, dir, "orders/module.go", src)
	g, err := Analyze(dir)
	if err != nil {
		t.Fatal(err)
	}
	var display Display
	code, err := g.renderDev(&display)
	if err != nil {
		t.Fatal(err)
	}
	if len(display.Handlers) != 5 || strings.Count(string(code), ".WithGuardNodes(1)") != 2 || strings.Count(string(code), ".WithGuardNodes(1, 2)") != 1 {
		t.Fatalf("expected two runs and one method addition, got %s", code)
	}
}
