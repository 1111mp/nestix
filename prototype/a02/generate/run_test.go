package generate_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"
)

const (
	handler  = "internal/users/handler.go"
	module   = "internal/users/module.go"
	output   = "internal/users/routes_gen.go"
	base     = "package users\nimport \"context\"\n// @Controller /users\ntype Controller struct{}\ntype Input struct { ID string `uri:\"id\"` }\n"
	get      = "// @GET /:id\nfunc (*Controller) Get(ctx context.Context,in Input)(string,error){return in.ID,nil}\n"
	skeleton = "package users\ntype Module struct{ h Controller }\n"
)

var cli string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "ginapp-test-*")
	if err != nil {
		panic(err)
	}
	cli = filepath.Join(dir, "ginapp")
	args := []string{"build"}
	// The watcher runs in a subprocess. Instrument it in race builds too.
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, s := range info.Settings {
			if s.Key == "-race" && s.Value == "true" {
				args = append(args, "-race")
				os.Setenv("GORACE", os.Getenv("GORACE")+" atexit_sleep_ms=0")
			}
		}
	}
	cmd := exec.Command("go", append(args, "-o", cli, "../cmd/ginapp")...)
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		os.RemoveAll(dir)
		panic(err)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

type project string

func (d project) write(t *testing.T, file, src string) {
	t.Helper()
	path := filepath.Join(string(d), file)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(src), 0644); err != nil {
		t.Fatal(err)
	}
}
func (d project) read(t *testing.T, file string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(string(d), file))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
func fixture(t *testing.T) project {
	t.Helper()
	d := project(t.TempDir())
	d.write(t, "go.mod", "module github.com/1111mp/gin-app/prototype/a02\n\ngo 1.26.4\n")
	d.write(t, "route/route.go", project("..").read(t, "route/route.go"))
	d.write(t, module, skeleton)
	d.write(t, handler, base+get)
	// Even a clean checkout needs Spec during discovery and type checking.
	d.write(t, "internal/users/use.go", "package users\nvar _ = (*Module).Spec\n")
	return d
}
func (d project) run(t *testing.T, fail bool, args ...string) string {
	t.Helper()
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir = string(d)
	cmd.Env = append(os.Environ(), "GOWORK=off")
	b, err := cmd.CombinedOutput()
	if (err != nil) != fail || fail && cmd.ProcessState.ExitCode() != 1 {
		t.Fatalf("%v: %v\n%s", args, err, b)
	}
	return string(b)
}
func (d project) gen(t *testing.T) {
	t.Helper()
	d.run(t, false, cli, "generate", "routes")
}
func require(t *testing.T, got string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(got, w) {
			t.Fatalf("missing %q in %s", w, got)
		}
	}
}

func TestR04R05Lifecycle(t *testing.T) {
	d := fixture(t)
	d.gen(t)
	original := d.read(t, output)
	require(t, original, `"GET", "/users/:id", 200`, `"internal/users/handler.go:6"`, "m.h.Get")
	d.run(t, false, "go", "test", "./...")
	d.gen(t)
	if d.read(t, output) != original {
		t.Fatal("non-deterministic generation")
	}
	changed := strings.Replace(base+get, "@GET /:id", "@GET /by/:id", 1)
	d.write(t, handler, changed)
	require(t, d.run(t, true, cli, "generate", "routes", "--check"), "stale")
	if d.read(t, output) != original {
		t.Fatal("check modified output")
	}
	d.gen(t)
	updated := d.read(t, output)
	require(t, updated, "/users/by/:id")
	if strings.Contains(updated, "/users/:id") || d.read(t, handler) != changed {
		t.Fatal("stale route or changed source")
	}
	d.run(t, false, cli, "generate", "routes", "--check")
	d.run(t, false, "go", "test", "./...")
	d.write(t, handler, "package users\n// @Controller /users\ntype Controller struct{}\n")
	d.gen(t)
	empty := d.read(t, output)
	require(t, empty, "Spec()", "return []ginappRoute.Route{}")
	if strings.Contains(empty, "m.h.Get") {
		t.Fatal("deleted method remains")
	}
	d.gen(t)
	if d.read(t, output) != empty || d.read(t, module) != skeleton {
		t.Fatal("unstable empty spec or modified module")
	}
	d.run(t, false, "go", "test", "./...")
}

func TestR02R11Diagnostics(t *testing.T) {
	d := fixture(t)
	d.gen(t)
	original := d.read(t, output)
	for _, tc := range []struct {
		name, from, to string
		line           int
		hint           string
	}{
		{"typo", "@GET", "@POTS", 6, "@POST"},
		{"status", "/:id", "/:id 201", 6, "@GET"},
		{"post204", "@GET /:id", "@POST /:id 204", 6, "@POST"},
		{"guard", "@GET", "@Guard", 6, "@GET"},
		{"duplicate", "@GET", "@POST /:id\n// @GET", 7, "handler.go:6"},
		{"prefix", "@GET", "@Controller /wrong\n// @GET", 6, "type Controller"},
		{"block", "// @GET /:id", "/* @GET /:id */", 6, "// @GET"},
		{"detached", "@GET /:id", "@GET /:id\n", 6, "Controller method"},
		{"path", "/:id", "//:id", 6, "@GET"},
		{"signature", "in Input", "in *Input", 6, "context.Context"},
		{"wrongContext", "ctx context.Context", "ctx context.CancelFunc", 6, "signature"},
		{"type", "in Input", "in Missing", 7, "Missing"},
		{"private", " Get(", " get(", 6, "signature"},
		{"jsonResult", "(string,error){return in.ID", "(chan int,error){return nil", 6, "JSON"},
		{"mixed", `uri:"id"`, `uri:"id" form:"id"`, 5, "mixes sources"},
		{"uri", `uri:"id"`, `uri:"name"`, 5, "ID"},
		{"wrongPathSource", `uri:"id"`, `form:"id"`, 5, `ID matches a path placeholder; use uri:"id"`},
		{"source", `uri:"id"`, `json:"id"`, 5, "invalid source"},
		{"field", "ID string", "Other float64; ID string", 5, "scalar"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d.write(t, handler, strings.Replace(base+get, tc.from, tc.to, 1))
			msg := d.run(t, true, cli, "generate", "routes")
			require(t, msg, fmt.Sprintf("handler.go:%d", tc.line), tc.hint)
			if d.read(t, output) != original {
				t.Fatal("failure overwrote old output")
			}
		})
	}
}

func TestR03R12Conflict(t *testing.T) {
	d := fixture(t)
	d.gen(t)
	before := d.read(t, output)
	for _, suffix := range []string{"", "/b"} {
		extra := strings.ReplaceAll(get, "Get", "Other")
		extra = strings.Replace(extra, "/:id", "/:name"+suffix, 1)
		d.write(t, "internal/users/extra.go", "package users\nimport \"context\"\n"+extra)
		src := base + get
		if suffix != "" {
			src = strings.Replace(src, "/:id", "/:id/a", 1)
		}
		d.write(t, handler, src)
		require(t, d.run(t, true, cli, "generate", "routes"), "extra.go:3", "handler.go:6", "conflicts")
		if d.read(t, output) != before {
			t.Fatal("conflict overwrote spec")
		}
	}
}

func TestR07R08Discovery(t *testing.T) {
	d := fixture(t)
	d.write(t, handler, strings.Replace(strings.Replace(base+get, "// @Controller /users", "// mail user@example.test", 1), "/:id", "/users/:id", 1))
	d.gen(t)
	before := d.read(t, output)
	d.write(t, handler, base+get)
	d.gen(t)
	if d.read(t, output) != before {
		t.Fatal("prefix changed effective route")
	}
	d.write(t, "internal/util/util.go", "package util\ntype Module struct{}\n")
	d.write(t, "internal/users/ignored_test.go", "package users\n// @POTS /\nfunc BadTestOnly(){}")
	d.write(t, "internal/users/ignored.go", "//go:build ignore\n\npackage users\n// @Guard\nfunc Bad(){}")
	d.write(t, "internal/users/other_gen.go", "// Code generated by another tool; DO NOT EDIT.\npackage users\n// @Guard\nfunc Bad(){}")
	d.write(t, handler, base+get+`
type Empty struct{}
// @GET /
func (Controller) List(context.Context,Empty)([]string,error){return nil,nil}
// @POST / 201
func (Controller) Create(context.Context,Empty)(int,error){return 0,nil}
// @POST /:id
func (Controller) Update(context.Context,Input)(int,error){return 0,nil}
func (Controller) Hidden(){}
`)
	d.gen(t)
	if _, err := os.Stat(filepath.Join(string(d), "internal/util/routes_gen.go")); !os.IsNotExist(err) {
		t.Fatal("unrelated Module got routes", err)
	}
	got := d.read(t, output)
	require(t, got, `"GET", "/users", 200`, `"POST", "/users", 201`, `"POST", "/users/:id", 200`)
	if strings.Contains(got, "Hidden") || strings.Count(got, ".Of(") != 4 {
		t.Fatal(got)
	}
	d.run(t, false, "go", "test", "./...")
}

func TestCandidateFailurePreservesAll(t *testing.T) {
	d := fixture(t)
	d.gen(t)
	before := d.read(t, output)
	d.write(t, handler, "package users\ntype Controller struct{}\n")
	d.write(t, "route/route.go", strings.Replace(d.read(t, "route/route.go"), "func Of[", "func Removed[", 1))
	// Only the new orders spec needs Of. Its temporary runtime has no Of.
	d.write(t, "internal/orders/module.go", strings.Replace(skeleton, "package users", "package orders", 1))
	d.write(t, "internal/orders/handler.go", strings.Replace(base+get, "package users", "package orders", 1))
	require(t, d.run(t, true, cli, "generate", "routes"), "candidate validation", "routes_gen.go", "ginappRoute.Of")
	if d.read(t, output) != before {
		t.Fatal("partially published candidate")
	}
	if _, err := os.Stat(filepath.Join(string(d), "internal/orders/routes_gen.go")); !os.IsNotExist(err) {
		t.Fatal("unexpected file", err)
	}
}
func TestProtectHandwritten(t *testing.T) {
	d := fixture(t)
	d.write(t, output, "package users\n")
	require(t, d.run(t, true, cli, "generate", "routes"), "refusing overwrite")
	if d.read(t, output) != "package users\n" {
		t.Fatal("overwrote user file")
	}
}

// Exercise the generated function without coupling the editable example to a
// fixed path, or requiring an HTTP adapter.
func TestGeneratedInvocation(t *testing.T) {
	d := fixture(t)
	d.write(t, "internal/users/handler_test.go", project(".").read(t, "testdata/handler_test.go"))
	d.write(t, handler, base+strings.Replace(get, "return in.ID,nil", "if in.ID!=\"u1\"{return \"\",ErrNotFound};return in.ID,nil", 1))
	d.write(t, "internal/users/error.go", "package users\nimport \"errors\"\nvar ErrNotFound=errors.New(\"USER_NOT_FOUND\")\n")
	d.gen(t)
	d.run(t, false, "go", "test", "-count=1", "./...")
}
