package compiler

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestLayoutLockRecovery(t *testing.T) {
	if dir := os.Getenv("NESTIX_TEST_LOCK_DIR"); dir != "" {
		lock, err := lockProject(dir)
		if err != nil {
			t.Fatal(err)
		}
		defer lock.Close()
		// Simulate a worker interrupted before its defers run.
		write(t, dir, ".nestix/stage-123/.owner", header)
		write(t, dir, ".nestix/stage-123/assembly.go", "partial")
		os.Exit(0)
	}
	dir := t.TempDir()
	lock, err := lockProject(dir)
	if err != nil {
		t.Fatal(err)
	}
	child := func() error {
		cmd := exec.Command(os.Args[0], "-test.run=^TestLayoutLockRecovery$")
		cmd.Env = append(os.Environ(), "NESTIX_TEST_LOCK_DIR="+dir)
		return cmd.Run()
	}
	if child() == nil {
		t.Fatal("concurrent writer acquired lock")
	}
	lock.Close()
	if err := child(); err != nil {
		t.Fatal(err)
	}
	recovered, err := lockProject(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer recovered.Close()
	write(t, dir, ".nestix/stage-other/assembly.go", "mine")
	clearStages(filepath.Join(dir, ".nestix"))
	if _, err := os.Stat(filepath.Join(dir, ".nestix/stage-123")); !os.IsNotExist(err) {
		t.Fatal("lost stage not cleaned")
	}
	if readSource(t, filepath.Join(dir, ".nestix/stage-other/assembly.go")) != "mine" {
		t.Fatal("removed unrelated file")
	}
}

func TestLayoutSwitch(t *testing.T) {
	dir := fixture(t)
	write(t, dir, "main.go", `package main
import app "github.com/1111mp/nestix"
import "shop.test/store/orders"
type private struct{}
func NewPrivate()*private{return &private{}}
var Root=app.Module{Providers:[]any{NewPrivate},Imports:[]app.Module{orders.Module}}
func main(){app.New(Root)}`)
	write(t, dir, "orders/module.go", `package orders
import app "github.com/1111mp/nestix"
type Service struct{}
var Module=app.Module{Providers:[]any{Service{}}}`)
	g, err := Analyze(dir)
	if err != nil {
		t.Fatal(err)
	}
	single, err := g.renderFiles(nil, false)
	if err != nil {
		t.Fatal(err)
	}
	multi, err := g.renderFiles(nil, true)
	if err != nil || len(multi) != 2 || !strings.Contains(string(multi[virtual]), "NewPrivate") {
		t.Fatalf("%v: %s", err, multi)
	}
	generate := func(files assembly, modular bool) string {
		t.Helper()
		path, err := publishFiles(t.Context(), dir, files, os.DevNull, modular)
		if err != nil {
			t.Fatal(err)
		}
		if readCache(dir, files.key(modular), modular) == nil || readCache(dir, files.key(modular), !modular) != nil {
			t.Fatal("incorrect layout cache")
		}
		return readSource(t, path)
	}
	original := generate(single, false)
	// Model a process dying between mkdir and writing its ownership marker.
	for path := range multi {
		if path != virtual {
			if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, path)), 0755); err != nil {
				t.Fatal(err)
			}
		}
	}
	baseline := generate(multi, true)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := publishFiles(ctx, dir, single, os.DevNull, false); err == nil || readCache(dir, multi.key(true), true) == nil {
		t.Fatal("cancellation replaced active overlay")
	}
	if readCache(dir, "stale", true) != nil {
		t.Fatal("stale snapshot accepted")
	}
	if _, err := os.Stat(filepath.Join(dir, singleFile)); !os.IsNotExist(err) {
		t.Fatal("stale single source")
	}
	bad := assembly{virtual: []byte(header + "package main\nvar _=doesNotExist\n")}
	for _, modular := range []bool{false, true} {
		if _, err := publishFiles(t.Context(), dir, bad, os.DevNull, modular); err == nil {
			t.Fatal("published invalid revision")
		}
		if readSource(t, filepath.Join(dir, generated, "overlay.json")) != baseline || readCache(dir, multi.key(true), true) == nil {
			t.Fatal("invalidated prior generation")
		}
	}
	m, _ := parseManifest([]byte(baseline))
	if err := os.Remove(filepath.Join(dir, m.Replace[virtual])); err != nil {
		t.Fatal(err)
	}
	if readCache(dir, multi.key(true), true) != nil {
		t.Fatal("missing source cached")
	}
	if generate(multi, true) != baseline {
		t.Fatal("repair changed manifest")
	}
	if generate(single, false) != original {
		t.Fatal("single overlay changed")
	}
	if dirs, err := os.ReadDir(filepath.Join(dir, ".nestix/modules")); err != nil || len(dirs) != 0 {
		t.Fatalf("stale package directories: %v, %v", dirs, err)
	}
	if paths, _ := filepath.Glob(filepath.Join(dir, generated, "node-*.go")); len(paths) != 0 {
		t.Fatal(paths)
	}
}

func TestLayoutManifestBoundaries(t *testing.T) {
	for _, file := range []string{"../../mine.go", generated + "../other.go", generated + "node-abc.go", "/tmp/app.go"} {
		if _, ok := parseManifest(overlay(file)); ok {
			t.Fatal(file)
		}
	}
}

func TestLayoutPreserveUnknownFiles(t *testing.T) {
	dir := t.TempDir()
	leaf := modulePrefix + strings.Repeat("a", 24) + "/assembly.go"
	pkg := filepath.Dir(filepath.Join(dir, leaf))
	write(t, pkg, "manual.go", "package mine")
	if err := prepareModules(dir, assembly{leaf: nil}); err == nil {
		t.Fatal("adopted handwritten package")
	}
	cleanModules(dir, manifest{})
	if readSource(t, filepath.Join(pkg, "manual.go")) != "package mine" {
		t.Fatal("modified unmanaged package")
	}
	out := filepath.Join(dir, generated)
	src := header + "package nodes"
	name := "node-" + digest([]byte(src)) + ".go"
	write(t, out, name, src+" // user edit")
	cleanUnused(out, manifest{})
	if readSource(t, filepath.Join(out, name)) != src+" // user edit" {
		t.Fatal("removed edited source")
	}
	write(t, out, name, src)
	cleanUnused(out, manifest{})
	if _, err := os.Stat(filepath.Join(out, name)); !os.IsNotExist(err) {
		t.Fatal("orphan not reclaimed")
	}
}
