package generate_test

import (
	"strings"
	"testing"
)

func sample(t *testing.T) project {
	d := project(t.TempDir())
	for _, file := range []string{
		"go.mod", "go.sum", "route/route.go", "route/error.go",
		"server/input.go", "server/build.go", "server/http.go", "cmd/demo/main.go",
		"internal/shop/app.go", "internal/shop/modules.go",
		"internal/orders/handler.go", "internal/orders/module.go", "internal/orders/service.go",
		handler, module, "internal/users/service.go",
		"internal/catalog/module.go", "internal/catalog/handler.go",
	} {
		d.write(t, file, project("..").read(t, file))
	}
	return d
}

// Recompile the demo after each edit without reusing any router.
func TestR03R04R06R07HTTP(t *testing.T) {
	d := sample(t)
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
	bare = strings.Replace(bare, "@GET /\n", "@GET /users\n", 1)
	verify("/users", strings.Replace(bare, "@GET /:id", "@GET /users/:id", 1))
	verify("/people", strings.Replace(original, "@Controller /users", "@Controller /people", 1))
	verify("", "package users\ntype Controller struct{ svc *service }\n")
	require(t, d.read(t, output), "return []ginappRoute.Route{}")
	// Both declarations are generated in separate packages and valid in isolation.
	d.write(t, "internal/catalog/handler.go", strings.ReplaceAll(strings.ReplaceAll(base+get, "package users", "package catalog"), "id", "name"))
	verify("conflict", original)
}

// Only handler.go changes between the two generations.
func TestR01R08SecondPost(t *testing.T) {
	d := sample(t)
	entry := d.read(t, "cmd/demo/main.go")
	mod := d.read(t, module)
	first, second, ok := strings.Cut(project(".").read(t, "testdata/posts.go.txt"), "// second endpoint")
	if !ok {
		t.Fatal("missing second POST fixture")
	}
	d.write(t, handler, d.read(t, handler)+first)
	d.write(t, "http_test.go", project(".").read(t, "testdata/post_test.go"))
	d.gen(t)
	d.run(t, false, "go", "test", "-count=1", "-run", "TestCreate", ".")
	src := d.read(t, handler) + second
	d.write(t, handler, src)
	require(t, d.run(t, true, cli, "generate", "routes", "--check"), "stale")
	d.gen(t)
	d.run(t, false, cli, "generate", "routes", "--check")
	d.run(t, false, "go", "test", "-count=1", "./...")
	if d.read(t, module) != mod || d.read(t, "cmd/demo/main.go") != entry || d.read(t, handler) != src {
		t.Fatal("generator changed hand-written code")
	}
}
