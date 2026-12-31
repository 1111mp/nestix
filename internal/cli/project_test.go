package cli

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/1111mp/nestix/internal/launch"
	"golang.org/x/mod/module"
	"golang.org/x/mod/zip"
)

func writeProjectFile(t *testing.T, name string, data []byte) {
	t.Helper()
	if err := os.WriteFile(name, data, 0600); err != nil {
		t.Fatal(err)
	}
}

func readProjectFile(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

const projectVersion = "v0.0.0"

// new and dev require a versioned framework, even when testing an unpublished
// checkout. Serve just this module from a temporary Go file proxy.
func projectEnvironment(t *testing.T, tmp string) {
	t.Helper()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}

	proxy := filepath.Join(tmp, "proxy")
	dir := filepath.Join(proxy, launch.Framework, "@v")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	base := filepath.Join(dir, projectVersion)
	writeProjectFile(t, filepath.Join(dir, "list"), []byte(projectVersion+"\n"))
	writeProjectFile(t, base+".info", []byte(`{"Version":"`+projectVersion+`","Time":"2000-01-01T00:00:00Z"}`))
	writeProjectFile(t, base+".mod", readProjectFile(t, filepath.Join(root, "go.mod")))
	f, err := os.Create(base + ".zip")
	if err != nil {
		t.Fatal(err)
	}
	err = zip.CreateFromDir(f, module.Version{Path: launch.Framework, Version: projectVersion}, root)
	if closeErr := f.Close(); err != nil || closeErr != nil {
		t.Fatal(err, closeErr)
	}
	env := func(name string) string {
		out, err := exec.Command("go", "env", name).Output()
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(out))
	}
	fileURL := func(path string) string {
		return (&url.URL{Scheme: "file", Path: "/" + strings.TrimPrefix(filepath.ToSlash(path), "/")}).String()
	}
	t.Setenv("GOPROXY", fileURL(proxy)+","+fileURL(filepath.Join(env("GOMODCACHE"), "cache/download"))+","+env("GOPROXY"))
	t.Setenv("GOMODCACHE", filepath.Join(tmp, "cache"))
	t.Setenv("GOFLAGS", "-modcacherw")
	t.Setenv("GONOSUMDB", launch.Framework)
	t.Setenv("GOWORK", "off")
	t.Chdir(tmp)
	t.Setenv("GOBIN", tmp)
}

func TestProject(t *testing.T) {
	tmp := t.TempDir()
	projectEnvironment(t, tmp)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	run := func(name string, args ...string) {
		t.Helper()
		cmd := exec.CommandContext(ctx, name, args...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %v\n%s", args, err, out)
		}
	}
	run("go", "install", launch.Framework+"/cmd/nestix@"+projectVersion)
	cli := filepath.Join(tmp, "nestix")
	if runtime.GOOS == "windows" {
		cli += ".exe"
	}
	run(cli, "new", "demo")
	t.Chdir("demo")
	run(cli, "g", "module", "users")
	writeProjectFile(t, "app.module.go", []byte(`package main
import ("github.com/1111mp/nestix";"demo/internal/users")
var AppModule=nestix.Module{Imports:[]nestix.Module{users.Module}}
`))
	writeProjectFile(t, "main.go", []byte(strings.Replace(string(readProjectFile(t, "main.go")), ":8080", "127.0.0.1:0", 1)))
	run(cli, "generate")
	run(cli, "build")
	file := filepath.Join(tmp, "demo", "bin", "demo")
	if runtime.GOOS == "windows" {
		file += ".exe"
	}
	if info, err := os.Stat(file); err != nil || info.Size() == 0 {
		t.Fatalf("build output: %v", err)
	}
	cmd := exec.CommandContext(ctx, cli, "dev")
	logs, err := cmd.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if runtime.GOOS == "windows" {
			_ = cmd.Process.Kill()
		} else {
			_ = cmd.Process.Signal(os.Interrupt)
		}
		_ = cmd.Wait()
	}()
	lines := bufio.NewScanner(logs)
	var endpoint string
	for lines.Scan() {
		line := lines.Text()
		t.Log(line)
		if _, address, ok := strings.Cut(line, "[Ready] "); ok {
			endpoint, _, _ = strings.Cut(address, " ")
			break
		}
		if strings.Contains(line, "failed.") {
			break
		}
	}
	if !strings.HasPrefix(endpoint, "http://127.0.0.1:") {
		t.Fatalf("no dev address: %v", lines.Err())
	}
	client := http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get(endpoint + "/api/users/u1")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != 200 || string(body) != `{"id":"u1"}` {
		t.Fatalf("%v: %d %s", err, resp.StatusCode, body)
	}
}
