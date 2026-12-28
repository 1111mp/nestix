package compiler

import (
	"path/filepath"
	"strings"
	"testing"
)

// Capture each built handler before the deliberately invalid listen address.
// No production accessors, shared ports or timing assumptions.
func checkHTTPAssembly(t *testing.T, dir string, builds int) {
	t.Helper()
	app, err := filepath.Abs("../../app.go")
	if err != nil {
		t.Fatal(err)
	}
	const hook = "return a.handler(routes)"
	src := readSource(t, app)
	if strings.Count(src, hook) != 1 {
		t.Fatal("cannot locate handler construction in app.go")
	}
	src = strings.Replace(src, hook, "h,e:=a.handler(routes); Probe=h;return h,e", 1)
	write(t, dir, ".probe/app.go", src+"\nvar Probe http.Handler\n")
	checkListenOverlay(t, dir, builds, map[string]string{app: filepath.Join(dir, ".probe/app.go")})
}

func TestLayoutRequestLifecycle(t *testing.T) {
	dir := fixture(t)
	for _, file := range []string{"main.go", "main_test.go", "orders/module.go", "policy/module.go"} {
		write(t, dir, file, readSource(t, filepath.Join("testdata/lifecycle", file)))
	}
	checkHTTPAssembly(t, dir, 2)
}
