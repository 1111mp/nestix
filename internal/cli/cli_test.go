package cli

import (
	"os"
	"strings"
	"testing"

	"github.com/1111mp/gin-app/internal/launch"
)

func TestInvalidCommands(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv(launch.Marker, "")
	for _, args := range [][]string{
		nil, {"new"}, {"new", "shop", "extra"}, {"g"}, {"g", "module"}, {"g", "controller", "users"},
		{"unknown"}, {"test", "extra"}, {"dev", "--watch=unknown"}, {"dev", "--watch=poll", "extra"},
		{"dev", "--watch"}, {"dev", "--watch="}, {"dev", "--watch=poll", "--watch=poll"},
		{"dev", "--ready-timeout=0"}, {"dev", "--ready-timeout=-1s"}, {"dev", "--unknown"}, {"test", "--watch=poll"}, {"generate", "extra"}, {"build", "--bad"},
		{"g", "module", "users", "extra"}, {launch.Command}, {launch.Command, "--help"},
	} {
		if err := Run(args, "v1.0.0"); err == nil || !strings.Contains(err.Error(), "usage:") {
			t.Errorf("%v: %v", args, err)
		}
	}
}

func TestVersionWithoutProject(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("PATH", "")
	for _, version := range []string{"(devel)", "v0.1.0"} {
		root := newRoot(version)
		var out strings.Builder
		root.SetOut(&out)
		root.SetArgs([]string{"--version"})
		if err := root.Execute(); err != nil || out.String() != "ginapp version "+version+"\n" {
			t.Fatalf("version %q: %v, output %q", version, err, out.String())
		}
	}
}

func TestHelpWithoutProject(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("PATH", "")
	for _, args := range [][]string{
		{"--help"}, {"-h"}, {"help"}, {"new", "shop", "--help"}, {"g", "--help"},
		{"g", "module", "users", "-h"}, {"help", "g", "module"}, {"dev", "--watch=poll", "--help"},
		{"generate", "-h"}, {"test", "--help"}, {"build", "--help"},
	} {
		root := newRoot("(devel)")
		var out strings.Builder
		root.SetOut(&out)
		root.SetArgs(args)
		if err := root.Execute(); err != nil || !strings.Contains(out.String(), "Usage:") ||
			strings.Contains(out.String(), launch.Command) {
			t.Errorf("%v: %v, output %q", args, err, out.String())
		}
	}
	if entries, err := os.ReadDir("."); err != nil || len(entries) != 0 {
		t.Fatalf("unexpected files: %v %v", entries, err)
	}
}

func TestVersionPin(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("GOWORK", "off")
	t.Setenv("GOPROXY", "off")
	write := func(path, data string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	for _, cfg := range []string{"", "cliVersion: latest", "cliVersion: v1", "cliVersion: v1.2.3\ncliVersion: v1.2.4", "cliVersion: v1.2.3\n---\n{}", "version: v1.2.3"} {
		write("ginapp.yaml", cfg)
		if err := preflight("v1.2.3"); err == nil || !strings.Contains(err.Error(), "ginapp.yaml") {
			t.Errorf("%q: %v", cfg, err)
		}
	}
	write("ginapp.yaml", "cliVersion: v1.2.3")
	write("go.mod", "module shop.test/app\n\ngo 1.26.4\nrequire "+launch.Framework+" v1.2.3\nreplace "+launch.Framework+" => ./local\n")
	if err := os.Mkdir("local", 0755); err != nil {
		t.Fatal(err)
	}
	write("local/go.mod", "module "+launch.Framework+"\n")
	if err := preflight("v1.2.3"); err == nil || !strings.Contains(err.Error(), "framework=./local@") {
		t.Fatal(err)
	}
}

func TestScaffoldRejectsUnsafeInput(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, name := range []string{"", "..", "a/b", "../users", "/tmp/shop", "x\\y", "_blank", "0abc", "a-b", "main", "vendor", "testdata", "type", "ginapp", "a\nb"} {
		for _, args := range [][]string{{"new", name}, {"g", "module", name}} {
			if err := Run(args, "v1.2.3"); err == nil || !strings.Contains(err.Error(), "invalid name") {
				t.Errorf("%q: %v", args, err)
			}
		}
	}
	if err := Run([]string{"new", "shop"}, "(devel)"); err == nil {
		t.Fatal("accepted unversioned CLI")
	}
	if entries, err := os.ReadDir("."); err != nil || len(entries) != 0 {
		t.Fatalf("unexpected files: %v %v", entries, err)
	}
}

func TestNewDependencyFailure(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("GOPROXY", "off")
	t.Setenv("GOMODCACHE", t.TempDir())
	if err := Run([]string{"new", "shop"}, "v1.2.3"); err == nil || !strings.Contains(err.Error(), "go mod tidy") {
		t.Fatal(err)
	}
	if _, err := os.Lstat("shop"); !os.IsNotExist(err) {
		t.Fatalf("partial project: %v", err)
	}
}

func TestDevGeneratorRejectsReplacedCLI(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv(devGenerator, "v1.2.3")
	err := Run([]string{"generate"}, "v1.2.4")
	if err == nil || !strings.Contains(err.Error(), "generator version changed from v1.2.3 to v1.2.4") {
		t.Fatalf("expected version change before reading project files, got %v", err)
	}
}
