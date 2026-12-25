package compiler

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBusinessEdit(t *testing.T) {
	const base = "package shop\n// @GET /hello\nfunc (s *UserService) Get() string { return \"old\" }\n"
	for _, tc := range []struct {
		old, new string
		ok       bool
	}{
		{"old", "new", true},
		{"return", "x := 1; if x > 0 { return \"ok\" }; return", true},
		{"return", "return", false},
		{"return", "return (", false},
		{"return", "/*go:directive*/ return", false},
		{"return", "Module.Providers = nil; return", false},
		{"return", "for Module = range xs {}; return", false},
		{"return", "_ = &Module; return", false},
		{"return", "copy(Module.Imports, xs); return", false},
		{"return", "clear(Module.Imports); return", false},
		{"return", "app.SetGlobalPrefix(prefix); return", false},
		{"return", "v.RegisterValidation(name, f); return", false},
		{"return", "v.RegisterValidationCtx(name, f); return", false},
		{"return", "v.RegisterAlias(name, rule); return", false},
		{"@GET", "@POST", false},
		{"Get()", "Get(id int)", false},
		{"package shop", "package shop\nimport \"fmt\"", false},
		{"package shop", "package shop\ntype DTO struct{ X string }", false},
	} {
		newSrc := strings.Replace(base, tc.old, tc.new, 1)
		if BusinessEdit("x.go", base, newSrc) != tc.ok || BusinessEdit("x.go", newSrc, base) != tc.ok {
			t.Errorf("unexpected result for %q", newSrc)
		}
	}
	for _, receiver := range []string{"Service", "OrderController", "Other"} {
		old := strings.Replace(base, "*UserService", receiver, 1)
		newSrc := strings.Replace(old, "old", "new", 1)
		if BusinessEdit("x.go", old, newSrc) != (receiver != "Other") || BusinessEdit("go.mod", old, newSrc) {
			t.Error(receiver)
		}
	}
	for _, body := range []string{"const k=\"old\"; v.RegisterAlias(k, rule)", "const k=\"old\"; app.SetGlobalPrefix(k)"} {
		old := strings.Replace(base, "return", body+"; return", 1)
		if BusinessEdit("x.go", old, strings.Replace(old, "old", "new", 1)) {
			t.Error(body)
		}
	}
}

func TestDevArtifacts(t *testing.T) {
	dir := t.TempDir()
	gen := filepath.Join(dir, ".ginapp", "generated")
	if err := os.MkdirAll(gen, 0755); err != nil {
		t.Fatal(err)
	}
	src := []byte(header + "package main\n")
	key := digest(src)
	put := func(name string, data []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(gen, name), data, 0644); err != nil {
			t.Fatal(err)
		}
	}
	put("assembly.go", src)
	if cachedAssembly(dir, key) != nil {
		t.Fatal("missing overlay")
	}
	put("overlay.json", overlay(".ginapp/generated/assembly.go"))
	if cachedAssembly(dir, key) == nil || cachedAssembly(dir, "bad") != nil {
		t.Fatal("digest mismatch")
	}
	put("assembly.go", append(src, ' '))
	if cachedAssembly(dir, key) != nil {
		t.Fatal("altered source")
	}
	put("assembly.go", src)
	put("overlay.json", overlay("other.go"))
	if cachedAssembly(dir, key) != nil {
		t.Fatal("altered overlay")
	}
}

func TestReuseEnvironment(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GOWORK", "off")
	t.Setenv("GOFLAGS", "")
	write := func(extra string) {
		if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.org/project\n"+extra), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write("")
	ctx := context.Background()
	if !isolated(ctx, dir) {
		t.Fatal("ordinary module")
	}
	t.Setenv("GOFLAGS", "-tags=other")
	if isolated(ctx, dir) {
		t.Fatal("custom flags")
	}
	t.Setenv("GOFLAGS", "")
	write("replace example.org/lib => ../lib\n")
	if isolated(ctx, dir) {
		t.Fatal("local replacement")
	}
}
