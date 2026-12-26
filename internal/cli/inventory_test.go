package cli

import (
	"slices"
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
