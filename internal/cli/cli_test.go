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
	for _, args := range [][]string{nil, {"unknown"}, {"test", "extra"}, {"dev", "--watch=unknown"}, {"dev", "--watch=poll", "extra"}, {launch.Command}} {
		if err := Run(args, "v1.0.0"); err == nil || !strings.Contains(err.Error(), "usage:") {
			t.Errorf("%v: %v", args, err)
		}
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
