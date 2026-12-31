package compiler

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func readSource(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestBuildDevRequiresFreshAbsolutePath(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "existing")
	if err := os.WriteFile(file, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"", "relative", dir, file} {
		if err := BuildDev(t.Context(), dir, path); err == nil || !strings.Contains(err.Error(), "dev output path") {
			t.Fatalf("output %q: %v", path, err)
		}
	}
	if readSource(t, file) != "keep" {
		t.Fatal("existing output changed")
	}
}

func TestFailedGenerationKeepsLastAssembly(t *testing.T) {
	dir := fixture(t)
	write(t, dir, "main.go", prelude+"var Root=app.Module{}\nfunc main(){app.New(Root)}")
	overlay, err := Generate(dir)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, ".nestix/generated/assembly.go")
	before := readSource(t, file)
	manifest := readSource(t, overlay)
	if _, err := publish(t.Context(), dir, []byte(header+"package main\nvar _ = badAssembly\n"), os.DevNull); err == nil || !strings.Contains(err.Error(), "badAssembly") {
		t.Fatalf("validation: %v", err)
	}
	if readSource(t, file) != before || readSource(t, overlay) != manifest {
		t.Fatal("failed build replaced working assembly")
	}
}

func TestProtectHandwritten(t *testing.T) {
	for _, file := range []string{virtual, ".nestix/generated/assembly.go", ".nestix/generated/overlay.json"} {
		t.Run(file, func(t *testing.T) {
			dir := t.TempDir()
			const original = "handwritten"
			write(t, dir, file, original)
			if _, err := publish(t.Context(), dir, []byte(header+"package main\n"), os.DevNull); err == nil || !strings.Contains(err.Error(), filepath.Base(file)) {
				t.Fatalf("expected collision at %s, got %v", file, err)
			}
			if readSource(t, filepath.Join(dir, file)) != original {
				t.Fatal("overwrote handwritten file")
			}
		})
	}
}

func TestExplicitConstruction(t *testing.T) {
	dir := fixture(t)
	write(t, dir, "main.go", `package main
import app "github.com/1111mp/nestix"
type Service struct{ Count int }
type Manual struct{ hidden *Service `+"`inject:\"\"`"+` }
func Make(s *Service) *Manual { return &Manual{hidden:s} }
type State struct{ Missing string `+"`inject:\"\"`"+` }
type Consumer struct{
    State
    First, Second *Manual `+"`json:\"-\" inject:\"\"`"+`
    Last *Manual
}
var Root = app.Module{Providers: []any{Consumer{}, Make, Service{}}}
func main(){ app.New(Root) }
`)
	g, err := Analyze(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Order) != 3 || len(g.Order[2].Inputs) != 2 || g.Order[2].Inputs[0] != g.Order[1] || g.Order[2].Inputs[1] != g.Order[1] {
		t.Fatal("expected a single shared manual provider")
	}
	src, err := g.render()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"return &Service{}", "New: Make, Inputs: []int{0}", "return &Consumer{First: d0, Second: d1}", "Inputs: []int{1, 1}"} {
		if !strings.Contains(string(src), want) {
			t.Fatalf("missing %q in %s", want, src)
		}
	}
}

func TestPrivateDependencyType(t *testing.T) {
	dir := fixture(t)
	write(t, dir, "main.go", `package main
import app "github.com/1111mp/nestix"
import "shop.test/store/orders"
func main(){ app.New(orders.Module) }`)
	write(t, dir, "orders/module.go", `package orders
import app "github.com/1111mp/nestix"
type store struct{}
func Open()*store{return &store{}}
type Service struct{ Store *store `+"`inject:\"\"`"+` }
var Module=app.Module{Providers:[]any{Open,Service{}}}`)
	g, err := Analyze(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = g.render(); err == nil || !strings.Contains(err.Error(), "module.go:5:") || !strings.Contains(err.Error(), "Service.Store: private dependency") {
		t.Fatalf("expected field diagnostic, got %v", err)
	}
}

// Run the consumer's own tests against both generated layouts.
func testGenerated(t *testing.T, dir string, httpProbe bool) {
	t.Helper()
	for _, layout := range []string{"single", "modular"} {
		t.Run(layout, func(t *testing.T) {
			err := WithAssembly(t.Context(), dir, layout == "modular", nil, func(dir, overlay string) error {
				if httpProbe {
					overlay = captureHandler(t, dir, overlay)
				}
				cmd := exec.CommandContext(t.Context(), "go", "test", "-trimpath", "-count=1", "-timeout=30s", "-overlay="+overlay, "-mod=readonly", ".")
				cmd.Dir = dir
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("generated application: %v\n%s", err, out)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

// Expose the built handler to httptest in the child build only.
func captureHandler(t *testing.T, dir, overlay string) string {
	t.Helper()
	var m manifest
	if err := json.Unmarshal([]byte(readSource(t, overlay)), &m); err != nil {
		t.Fatal(err)
	}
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
	m.Replace[app] = filepath.Join(dir, ".probe/app.go")
	write(t, dir, "probe.json", string(m.bytes()))
	return filepath.Join(dir, "probe.json")
}
