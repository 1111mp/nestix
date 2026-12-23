package generate_test

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestDevHTTP(t *testing.T) {
	t.Run("events", func(t *testing.T) { testDevHTTP(t, false) })
	t.Run("poll", func(t *testing.T) { testDevHTTP(t, true) })
}

func testDevHTTP(t *testing.T, poll bool) {
	d := sample(t)
	const handler = "internal/orders/handler.go"
	original := d.read(t, handler)
	entry, mod := d.read(t, "cmd/demo/main.go"), d.read(t, "internal/orders/module.go")
	bad := strings.Replace(original, "@POST", "@POTS", 1)
	d.write(t, handler, bad)
	// Keep the port occupied until both first-run failure modes are observed.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	addr := ln.Addr().String()
	tmp := t.TempDir()
	cmd := exec.Command(cli, "dev")
	if poll {
		cmd.Args = append(cmd.Args, "--watch=poll")
	}
	cmd.Dir = string(d)
	cmd.Env = append(os.Environ(), "GOWORK=off", "GIN_MODE=release", "GINAPP_DEV_ADDR="+addr, "TMPDIR="+tmp)
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	cmd.Stdout, cmd.Stderr = w, w
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	w.Close()
	lines := make(chan string, 512)
	go func() {
		defer close(lines)
		s := bufio.NewScanner(r)
		for s.Scan() {
			lines <- s.Text()
		}
	}()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	stop := func() {
		_ = cmd.Process.Signal(syscall.SIGTERM)
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(12 * time.Second):
			cmd.Process.Kill()
			t.Error("dev did not exit")
		}
	}
	defer func() {
		if stop != nil {
			stop()
		}
	}()
	var history strings.Builder
	until := func(token string) string {
		t.Helper()
		deadline := time.After(60 * time.Second)
		for {
			select {
			case line, ok := <-lines:
				if !ok {
					t.Fatalf("dev exited before %q:\n%s", token, history.String())
				}
				fmt.Fprintln(&history, line)
				if strings.Contains(line, token) {
					return line
				}
			case <-deadline:
				t.Fatalf("timeout waiting for %q:\n%s", token, history.String())
			}
		}
	}
	var pid int
	gone := func() {
		t.Helper()
		if pid > 0 && syscall.Kill(pid, 0) != syscall.ESRCH {
			t.Fatalf("pid %d still alive", pid)
		}
	}
	serving := func(v string) {
		t.Helper()
		line := until("dev: serving ")
		gone()
		require(t, line, "serving "+v+" ", "addr="+addr)
		_, tail, _ := strings.Cut(line, "pid=")
		if _, err := fmt.Sscan(tail, &pid); err != nil || pid <= 0 {
			t.Fatal(line)
		}
	}
	client := http.Client{Timeout: 2 * time.Second}
	defer client.CloseIdleConnections()
	post := func(path string, status int, body string) {
		t.Helper()
		resp, err := client.Post("http://"+addr+path, "application/json", strings.NewReader(`{"user_id":"u1","quantity":2}`))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode != status || !strings.Contains(string(b), body) {
			t.Fatalf("%s: %d %s %v", path, resp.StatusCode, b, err)
		}
	}
	save := func(src string) time.Time {
		t.Helper()
		d.write(t, handler, src)
		return time.Now()
	}
	mode := "watch=fsnotify"
	if poll {
		mode = "watch=poll (1s)"
	}
	require(t, until("dev: watch="), mode)
	require(t, until("not listening"), "generate:", handler+":", "@POTS")
	save(original)
	until("dev: not listening")
	require(t, history.String(), "listen "+addr, "start failed")
	ln.Close()
	save(original + "\n")
	serving("v3")
	post("/orders", 201, `"id":"1"`)
	second := original + `
// @POST /more 201
func (h Controller) More(ctx context.Context, in input) (Order, error) {
 return h.Create(ctx,in)
}
`
	// Replace the inode as an editor doing an atomic save would.
	d.write(t, ".save", second)
	if err := os.Rename(filepath.Join(string(d), ".save"), filepath.Join(string(d), handler)); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	serving("v4")
	post("/more", 201, `"id":"1"`)
	t.Log("add POST", time.Since(start))
	post("/orders", 201, `"id":"2"`)
	require(t, history.String(), "POST /more -> "+handler+":", " More")
	if d.read(t, "cmd/demo/main.go") != entry || d.read(t, "internal/orders/module.go") != mod || d.read(t, handler) != second {
		t.Fatal("handwritten files changed")
	}
	start = save(bad)
	line := until("still serving")
	t.Log("diagnostic", time.Since(start), line)
	require(t, line, handler+":", "@POTS", fmt.Sprintf("still serving v4 pid=%d", pid))
	post("/more", 201, `"id":"3"`)
	// The assembly stub permits an external declaration. Only the linker sees the missing symbol.
	d.write(t, "cmd/demo/broken.s", "// empty\n")
	d.write(t, "cmd/demo/broken.go", "package main\nfunc missing()\nfunc init(){ missing() }\n")
	save(second)
	require(t, until("still serving"), "build:", fmt.Sprintf("still serving v4 pid=%d", pid))
	require(t, history.String(), "main.missing")
	post("/more", 201, `"id":"4"`)
	if err := os.Remove(filepath.Join(string(d), "cmd/demo/broken.go")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(string(d), "cmd/demo/broken.s")); err != nil {
		t.Fatal(err)
	}
	moved := strings.Replace(second, "/more", "/moved", 1)
	if !poll {
		for i := 0; i < 9; i++ {
			save(fmt.Sprintf("%s\n// edit %d\n", original, i))
			time.Sleep(50 * time.Millisecond)
		}
	}
	start = save(moved)
	serving("v7")
	post("/moved", 201, `"id":"1"`)
	t.Log("move POST after repair", time.Since(start))
	post("/more", 404, "")
	// A cross-module conflict only becomes visible when the new demo starts.
	save(moved + `
type empty struct{}
// @GET /catalog
func (Controller) Clash(context.Context,empty)(string,error){return "",nil}
`)
	until("dev: restarting v7")
	serving("v7")
	require(t, history.String(), "conflicts with")
	post("/moved", 201, `"id":"1"`)
	save(second)
	until("preparing v9")
	start = save("package orders\nimport \"context\"\ntype Creator interface{ Create(context.Context,string,int)(Order,error) }\ntype Controller struct{svc Creator}\n")
	until("discarded v9")
	serving("v10")
	post("/orders", 404, "")
	post("/moved", 404, "")
	post("/more", 404, "")
	t.Log("delete all during rebuild", time.Since(start))
	require(t, d.read(t, "internal/orders/routes_gen.go"), "return []ginappRoute.Route{}")
	save(d.read(t, handler))
	d.write(t, "internal/orders/routes_gen.go", d.read(t, "internal/orders/routes_gen.go")+"\n")
	quiet := time.After(650 * time.Millisecond)
	if poll {
		quiet = time.After(1200 * time.Millisecond)
	}
	for {
		select {
		case line, ok := <-lines:
			if !ok || strings.Contains(line, "dev:") {
				t.Fatalf("unexpected dev activity: %q", line)
			}
		case <-quiet:
			// Interrupt an in-flight reload while the previous child is still live.
			save(original)
			until("preparing v11")
			stop()
			stop = nil
			gone()
			if c, err := net.DialTimeout("tcp", addr, time.Second); err == nil {
				c.Close()
				t.Fatal("port still open")
			}
			if dirs, _ := filepath.Glob(filepath.Join(tmp, "ginapp-dev-*")); len(dirs) != 0 {
				t.Fatal(dirs)
			}
			return
		}
	}
}
