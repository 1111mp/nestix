package cli

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/1111mp/nestix/internal/compiler"
)

func TestDevAddress(t *testing.T) {
	for addr, want := range map[string]string{
		"[::]:8123":       "http://localhost:8123 (bound [::]:8123)",
		"0.0.0.0:8123":    "http://localhost:8123 (bound 0.0.0.0:8123)",
		"[::1]:1234":      "http://[::1]:1234",
		"127.0.0.1:61234": "http://127.0.0.1:61234",
	} {
		if got := address(addr); got != want {
			t.Errorf("%s: %s", addr, got)
		}
	}
}

func TestDevRoutes(t *testing.T) {
	live := &child{routes: map[string]string{"POST /users": "POST /v1/users", "/users/:id": "GET /v1/users/:id"}}
	got := describe(live, compiler.Display{Handlers: map[string]string{"/users/:id": "users.Controller.Get"}})
	if !slices.Equal(got.routes, []string{"GET /v1/users/:id → users.Controller.Get", "POST /v1/users"}) {
		t.Fatal(got)
	}
}

func TestModuleLines(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	var log strings.Builder
	defer output.SetOutput(output.Writer())
	output.SetOutput(&log)
	var last *inventory
	check := func(current inventory, want []string) {
		t.Helper()
		log.Reset()
		current.ready(last, "localhost:8080", false, 0)
		last = &current
		lines := strings.Split(strings.TrimSuffix(log.String(), "\n"), "\n")
		if len(lines) > 1 && strings.Contains(lines[len(lines)-2], "[Routes] 0 routes") {
			lines = append(lines[:len(lines)-2], lines[len(lines)-1])
		}
		if len(lines) != len(want)+1 || !strings.Contains(lines[len(lines)-1], "[Ready] ") {
			t.Fatalf("unexpected inventory: %s", log.String())
		}
		for j, name := range want {
			if !strings.HasSuffix(lines[j], " [Modules] "+name) {
				t.Fatalf("module %d: %s", j, lines[j])
			}
		}
	}
	empty := inventory{}
	check(empty, nil)
	names := make([]string, 100)
	for j := range names {
		names[j] = fmt.Sprintf("m%d.Module", j)
	}
	many := inventory{modules: names}
	check(many, names)
	check(many, nil)
	check(inventory{modules: names[:2]}, names[:2])
	check(empty, nil)
	if !strings.Contains(log.String(), "0 modules · 0 routes") {
		t.Fatal(log.String())
	}
}
