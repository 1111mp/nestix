package compiler

import (
	"encoding/json"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Exercise the generated entrypoint and a cross-module interface view. Trace
// launch.Listen only in the child build, without introducing a production hook.
func TestProviderErrors(t *testing.T) {
	dir := fixture(t)
	write(t, dir, "users/module.go", `package users
import (
	"fmt"
	app "github.com/1111mp/nestix"
)
type Config struct{}
type Lookup interface{ Name() string }
type service struct{}
func (*service) Name() string { return "Ada" }
type StartupError struct{}
func (*StartupError) Error() string{return "startup failed"}
var ErrStartup = &StartupError{}
var Fail bool
func NewService(c *Config) (*service, error) {
	if c == nil { panic("missing config") }
	if Fail { return nil, fmt.Errorf("users: %w", ErrStartup) }
	return &service{}, nil
}
var Module = app.Module{
	Providers: []any{Config{}, NewService},
	Exports: []any{app.Export[Lookup]()},
}`)
	write(t, dir, "main.go", `package main
import (
	app "github.com/1111mp/nestix"
	"shop.test/store/users"
)
var calls int
type Consumer struct{}
func NewConsumer(s users.Lookup) *Consumer {
	if s.Name() != "Ada" { panic("bad service") }
	calls++
	return &Consumer{}
}
var Root = app.Module{Imports: []app.Module{users.Module}, Providers: []any{NewConsumer}}
func main() { app.New(Root) }`)
	write(t, dir, "main_test.go", `package main
import (
	"errors"
	"net"
	"strings"
	"testing"
	app "github.com/1111mp/nestix"
	"shop.test/store/users"
)
func TestStartup(t *testing.T) {
	users.Fail = true
	err := app.New(Root).Listen("failure")
	var cause *users.StartupError
	if !errors.Is(err, users.ErrStartup) || !errors.As(err, &cause) || cause != users.ErrStartup || calls != 0 {
		t.Fatalf("failure: %v, calls %d", err, calls)
	}
	if !strings.HasPrefix(err.Error(), "nestix [startup]: ") {
		t.Fatalf("unexpected Fx details: %v", err)
	}
	for _, part := range []string{"users.Module.NewService", "Root.NewConsumer", "users.Lookup", "check the constructor", "users: startup failed"} {
		if !strings.Contains(err.Error(), part) { t.Fatalf("missing %q in %v", part, err) }
	}
	users.Fail = false
	// Invalid address stops the successful graph at the real listen call.
	var addr *net.AddrError
	if err := app.New(Root).Listen("success"); !errors.As(err, &addr) || calls != 1 {
		t.Fatalf("success: %v, calls %d", err, calls)
	}
}`)
	checkStartupProbe(t, dir)
}

func checkStartupProbe(t *testing.T, dir string) {
	t.Helper()
	checkListenAttempts(t, dir, 1)
}

func checkListenAttempts(t *testing.T, dir string, successes int) {
	t.Helper()
	checkListenOverlay(t, dir, successes, nil)
}

func checkListenOverlay(t *testing.T, dir string, successes int, extra map[string]string) {
	t.Helper()
	listener, err := filepath.Abs("../launch/listen.go")
	if err != nil {
		t.Fatal(err)
	}
	const start = "var cfg net.ListenConfig"
	// Emit the whole record in one write so concurrent Gin logs cannot split it.
	src := strings.Replace(readSource(t, listener), start, `os.Stderr.WriteString("listen-attempt " + addr + "\n")
	`+start, 1)
	write(t, dir, ".probe/listen.go", src)
	for _, layout := range []string{"single", "modular"} {
		t.Run(layout, func(t *testing.T) {
			err := WithAssembly(t.Context(), dir, layout == "modular", nil, func(dir, overlay string) error {
				var m manifest
				if err := json.Unmarshal([]byte(readSource(t, overlay)), &m); err != nil {
					return err
				}
				for file, replacement := range extra {
					m.Replace[file] = replacement
				}
				m.Replace[listener] = filepath.Join(dir, ".probe/listen.go")
				write(t, dir, "probe.json", string(m.bytes()))
				cmd := exec.CommandContext(t.Context(), "go", "test", "-count=1", "-timeout=30s", "-overlay=probe.json", "-mod=readonly", "-v", ".")
				cmd.Dir = dir
				out, err := cmd.CombinedOutput()
				if testing.Verbose() {
					for line := range strings.SplitSeq(string(out), "\n") {
						if strings.Contains(line, "requests=") && strings.Contains(line, "heap=") {
							t.Log(line)
						}
					}
				}
				if err != nil || strings.Count(string(out), "listen-attempt") != successes || strings.Count(string(out), "listen-attempt success") != successes {
					t.Fatalf("expected only the successful graph to attempt listening: %v\n%s", err, out)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}
