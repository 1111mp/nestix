package compiler

import "testing"

func TestConfigStartup(t *testing.T) {
	dir := fixture(t)
	write(t, dir, "main.go", `package main

import (
	"fmt"
	app "github.com/1111mp/nestix"
	"github.com/1111mp/nestix/appconfig"
)

type Settings struct {
	Token string `+"`env:\"PRIVATE_KEY\" validate:\"required\"`"+`
	Port  int    `+"`env:\"PRIVATE_PORT\" default:\"8080\" validate:\"min=1,max=65535\"`"+`
}
type Extra struct{}

func Load(lookup appconfig.Lookup, extra *Extra) (*Settings, error) {
	if extra == nil {
		panic("missing dependency")
	}
	cfg, err := appconfig.Load[Settings](lookup)
	if err != nil {
		return nil, fmt.Errorf("secret wrapper: %w", err)
	}
	return cfg, nil
}

var Root = app.Module{Providers: []any{Extra{}, Load}}

func main() { app.New(Root) }
`)
	write(t, dir, "main_test.go", `package main

import (
	"errors"
	app "github.com/1111mp/nestix"
	"github.com/1111mp/nestix/appconfig"
	"net"
	"testing"
)

func TestConfig(t *testing.T) {
	for _, tc := range []struct{ token, port, reason string }{
		{"", "", "Token: required"}, {"secret", "secret-invalid", "Port: invalid integer"},
		{"secret", "0", "Port: validation failed"}, {"secret", "65536", "Port: validation failed"},
		{"secret", "", ""},
	} {
		a := app.New(Root)
		a.SetConfigLookup(func(key string) (string, bool) {
			if key == "PRIVATE_KEY" {
				return tc.token, tc.token != ""
			}
			return tc.port, tc.port != ""
		})
		if tc.reason == "" {
			var addr *net.AddrError
			if err := a.Listen("success"); !errors.As(err, &addr) {
				t.Fatal(err)
			}
			continue
		}
		err := a.Listen("failure")
		var diagnostic *appconfig.Error
		if !errors.As(err, &diagnostic) || err.Error() != "config "+tc.reason {
			t.Fatalf("unsafe or missing diagnostic: %v", err)
		}
	}
}
`)
	testGenerated(t, dir, false)
}
