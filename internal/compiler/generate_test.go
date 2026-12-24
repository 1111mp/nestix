package compiler

import (
	"bytes"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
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

// tests/shop.sh runs this test in its disposable, no-replace copy only.
func TestGeneratedShop(t *testing.T) {
	dir := os.Getenv("GINAPP_TEST_SHOP")
	if dir == "" {
		t.Skip("run tests/shop.sh")
	}
	// Never mutate the supplied source tree during fault injection.
	if _, err := Generate(dir); err != nil {
		t.Fatal(err)
	}
	copyDir := t.TempDir()
	if err := os.CopyFS(copyDir, os.DirFS(dir)); err != nil {
		t.Fatal(err)
	}
	dir = copyDir
	snapshot := func() string {
		t.Helper()
		overlay, err := Generate(dir)
		if err != nil {
			t.Fatal(err)
		}
		return readSource(t, overlay) + readSource(t, filepath.Join(dir, ".ginapp/generated/assembly.go"))
	}
	original := snapshot()
	if strings.Contains(original, "getInput") || strings.Count(original, "route.Of(") != 2 {
		t.Fatal(original)
	}
	if snapshot() != original {
		t.Fatal("second generation changed output")
	}
	generated := filepath.Join(dir, ".ginapp/generated")
	if err := os.RemoveAll(generated); err != nil {
		t.Fatal(err)
	}
	if snapshot() != original {
		t.Fatal("rebuild changed output")
	}
	write(t, dir, ".ginapp/generated/unrelated", "keep")
	if _, err := publish(t.Context(), dir, []byte(header+"package main\nvar _ = badAssembly\n"), os.DevNull); err == nil || !strings.Contains(err.Error(), "badAssembly") {
		t.Fatalf("bad assembly: %v", err)
	}
	orders := "internal/orders/controller.go"
	controller := readSource(t, filepath.Join(dir, orders))
	write(t, dir, orders, strings.Replace(controller, "@Controller /orders", "@Controller /users", 1))
	if _, err := Generate(dir); err == nil || !strings.Contains(err.Error(), "orders/controller.go:") || !strings.Contains(err.Error(), "users/controller.go:") || !strings.Contains(err.Error(), "GET /users/:id") {
		t.Fatalf("conflict: %v", err)
	} else {
		t.Log(err)
	}
	if readSource(t, filepath.Join(generated, "overlay.json"))+readSource(t, filepath.Join(generated, "assembly.go")) != original {
		t.Fatal("failure damaged last good output")
	}
	write(t, dir, orders, controller)
	mod := "internal/orders/module.go"
	module := readSource(t, filepath.Join(dir, mod))
	write(t, dir, mod, strings.Replace(module, "[]any{NewController}", "[]any{}", 1))
	if s := snapshot(); strings.Contains(s, "/orders") || !strings.Contains(s, "/users") || readSource(t, filepath.Join(generated, "unrelated")) != "keep" {
		t.Fatal(s)
	}
	write(t, dir, mod, module)
	// Instrument the actual private service. Neither endpoint can fake identity
	// by merely returning the same user data from two different instances.
	file := "internal/users/service.go"
	svc := readSource(t, filepath.Join(dir, file))
	instrumented := strings.Replace(svc, "import (", "import (\n \"fmt\"", 1)
	instrumented = strings.Replace(instrumented, "return &service", "s := &service", 1)
	instrumented = strings.Replace(instrumented, "\n}\n\nfunc (s *service) Get", "\n fmt.Printf(\"new %p\\n\",s);return s\n}\n\nfunc (s *service) Get", 1)
	instrumented = strings.Replace(instrumented, "if err := ctx.Err()", `fmt.Printf("get %p %s\n",s,id);if err := ctx.Err()`, 1)
	write(t, dir, file, instrumented)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	addr := ln.Addr().String()
	main := readSource(t, filepath.Join(dir, "main.go"))
	write(t, dir, "main.go", strings.Replace(main, ":8080", addr, 1))

	if snapshot() != original {
		t.Fatal("restoration changed output")
	}
	bin := filepath.Join(t.TempDir(), "shop")
	build := exec.Command("go", "build", "-trimpath", "-mod=readonly", "-overlay=.ginapp/generated/overlay.json", "-o", bin, ".")
	build.Dir = dir
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	var log bytes.Buffer
	cmd := exec.Command(bin)
	cmd.Dir = filepath.Dir(bin)
	cmd.Env = []string{"GIN_MODE=release"}
	cmd.Stdout, cmd.Stderr = &log, &log
	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait(); close(done) }()
	defer func() { cmd.Process.Kill(); <-done; t.Log(log.String()) }()
	client := http.Client{Timeout: time.Second}
	defer client.CloseIdleConnections()
	for i, tc := range []struct {
		path   string
		status int
		body   string
	}{
		{"/api/users/u1", 200, `{"id":"u1"}`},
		{"/api/orders/u1", 200, `{"id":"u1"}`},
		{"/api/users/missing", 404, `{"code":"USER_NOT_FOUND"}`},
		{"/users/u1", 404, "404 page not found"},
	} {
		deadline := time.Now().Add(5 * time.Second)
		var res *http.Response
		for {
			res, err = client.Get("http://" + addr + tc.path)
			if err == nil {
				break
			}
			if i != 0 || time.Now().After(deadline) {
				t.Fatal(err)
			}
			select {
			case err := <-done:
				t.Fatalf("early exit: %v", err)
			case <-time.After(20 * time.Millisecond):
			}
		}
		data, err := io.ReadAll(res.Body)
		res.Body.Close()
		t.Log(tc.path, res.StatusCode, string(data))
		if err != nil || res.StatusCode != tc.status || string(data) != tc.body {
			t.Fatalf("%s: unexpected HTTP result %v", tc.path, err)
		}
	}
	if err := cmd.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("shutdown timeout")
	}
	matches := regexp.MustCompile(`new (0x[0-9a-f]+)`).FindAllStringSubmatch(log.String(), -1)
	if len(matches) != 1 {
		t.Fatal("expected exactly one service")
	}
	id := matches[0][1]
	if strings.Count(log.String(), fmt.Sprintf("get %s u1", id)) != 2 || !strings.Contains(log.String(), "get "+id+" missing") {
		t.Fatal("controllers did not share service")
	}
}

func TestProtectHandwritten(t *testing.T) {
	for _, file := range []string{virtual, ".ginapp/generated/assembly.go", ".ginapp/generated/overlay.json"} {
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
import app "github.com/1111mp/gin-app"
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
import app "github.com/1111mp/gin-app"
import "shop.test/store/orders"
func main(){ app.New(orders.Module) }`)
	write(t, dir, "orders/module.go", `package orders
import app "github.com/1111mp/gin-app"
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
