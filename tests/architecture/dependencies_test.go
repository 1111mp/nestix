// Package architecture checks production imports, including transitive dependencies.
package architecture

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

const root = "github.com/1111mp/nestix"

func under(path, prefix string) bool {
	return path == prefix || strings.HasPrefix(path, prefix+"/")
}

func tool(path string) bool {
	return under(path, "cmd/nestix") || under(path, "internal/cli") ||
		under(path, "internal/compiler") || under(path, "internal/watcher")
}

func lower(path string) bool {
	return under(path, "appconfig") || under(path, "internal/declaration") ||
		under(path, "internal/launch") || under(path, "route") || under(path, "internal/runtime") || under(path, "internal/adapter/gin")
}

// Paths are relative to the module. "." denotes the public nestix package.
func legacy(path string) bool {
	for _, prefix := range []string{
		"cmd/app", "config", "docs", "ent", "pkg", "internal/app", "internal/dto",
		"internal/middleware", "internal/modules", "internal/observability",
		"internal/router", "internal/rpc", "internal/tasks",
	} {
		if under(path, prefix) {
			return true
		}
	}
	return false
}

func forbidden(from, to string) bool {
	switch {
	case legacy(to):
		return true
	case from == "." || lower(from):
		// Keep the old application and the build toolchain out of the runtime.
		return to == "." || tool(to)
	}
	return false
}

func TestBoundaries(t *testing.T) {
	// Exercise the rules independently of the current imports.
	for _, tc := range []struct {
		from, to string
		block    bool
	}{
		{"cmd/nestix", "internal/cli", false},
		{"internal/cli", "internal/app", true},
		{"internal/launch", ".", true},
		{".", "internal/runtime", false},
		{".", "internal/app", true},
		{".", "internal/compiler/scan", true},
		{"route", ".", true},
		{"internal/runtime", "internal/cli", true},
		{"internal/adapter/gin", "route", false},
		{"internal/adapter/gin", "internal/watcher", true},
		{"internal/cli", "internal/compiler", false},
	} {
		if forbidden(tc.from, tc.to) != tc.block {
			t.Errorf("%s -> %s: want blocked=%t", tc.from, tc.to, tc.block)
		}
	}
}

func TestProductionDependencies(t *testing.T) {
	cmd := exec.Command("go", "list", "-mod=readonly", "-f", `{{.ImportPath}} {{.Name}} {{join .Deps " "}}`, "./...")
	cmd.Dir = "../.."
	cmd.Env = append(os.Environ(), "GOWORK=off")
	out, err := cmd.Output()
	if err != nil {
		if e, ok := err.(*exec.ExitError); ok {
			t.Log(string(e.Stderr))
		}
		t.Fatal(err)
	}
	foundCLI, foundRoot := false, false
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			t.Fatalf("invalid go list output: %q", line)
		}
		from := relative(fields[0])
		if legacy(from) {
			t.Errorf("legacy package returned: %s", from)
		}
		if from == "cmd/nestix" && fields[1] == "main" {
			foundCLI = true
		}
		if from == "." {
			foundRoot = true
			if fields[1] != "nestix" {
				t.Errorf("root package = %s, want nestix", fields[1])
			}
		}
		for _, dep := range fields[2:] {
			if under(dep, root) && forbidden(from, relative(dep)) {
				t.Errorf("%s depends on %s", fields[0], dep)
			}
		}
	}
	if !foundRoot {
		t.Fatal("missing nestix root package")
	}
	if !foundCLI {
		t.Fatal("missing cmd/nestix main package")
	}
}

func relative(path string) string {
	if path == root {
		return "."
	}
	return strings.TrimPrefix(path, root+"/")
}
