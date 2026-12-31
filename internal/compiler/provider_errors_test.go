package compiler

import "testing"

// Exercise the generated entrypoint and a cross-module interface view.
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
	testGenerated(t, dir, false)
}
