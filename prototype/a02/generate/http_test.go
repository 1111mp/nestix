package generate_test

import (
	"strings"
	"testing"
)

// Recompile the actual two-module sample after each source edit. Never mutate
// the checkout or reuse a router from the previous build.
func TestR03R04R06R07HTTP(t *testing.T) {
	d := project(t.TempDir())
	for _, file := range []string{
		"go.mod", "go.sum", "route/route.go", "route/error.go",
		"server/build.go", "server/http.go", "cmd/demo/main.go",
		handler, module, "internal/users/service.go",
		"internal/catalog/module.go", "internal/catalog/handler.go",
	} {
		d.write(t, file, project("..").read(t, file))
	}
	original := d.read(t, handler)
	test := project(".").read(t, "testdata/http_test.go")
	verify := func(prefix, src string) {
		t.Helper()
		d.write(t, handler, src)
		d.write(t, "http_test.go", strings.Replace(test, "PREFIX", prefix, 1))
		d.gen(t)
		d.run(t, false, cli, "generate", "routes", "--check")
		if d.read(t, handler) != src {
			t.Fatal("generator modified handler")
		}
		d.run(t, false, "go", "test", "-count=1", "./...")
	}
	verify("/users", original)
	bare := strings.Replace(original, "// @Controller /users", "", 1)
	verify("/users", strings.Replace(bare, "@GET /:id", "@GET /users/:id", 1))
	verify("/people", strings.Replace(original, "@Controller /users", "@Controller /people", 1))
	verify("", "package users\ntype Controller struct{ svc *service }\n")
	require(t, d.read(t, output), "return []ginappRoute.Route{}")
	// Both declarations are generated in separate packages and valid in isolation.
	d.write(t, "internal/catalog/handler.go", strings.ReplaceAll(strings.ReplaceAll(base+get, "package users", "package catalog"), "id", "name"))
	verify("conflict", original)
}
