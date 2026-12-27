package appconfig

import (
	"os"
	"testing"
)

type source map[string]string

func (s source) lookup(key string) (string, bool) { v, ok := s[key]; return v, ok }

func TestLoad(t *testing.T) {
	type Settings struct {
		Name    string `env:"NAME" default:"demo"`
		Port    uint16 `env:"PORT" default:"8080" validate:"min=1"`
		Debug   bool   `env:"DEBUG" default:"true"`
		Limit   int8   `env:"LIMIT"`
		Hidden  string `env:"-"`
		Ignored string
	}
	for _, tc := range []struct {
		input   source
		want    Settings
		failure string
	}{
		{nil, Settings{Name: "demo", Port: 8080, Debug: true}, ""},
		{source{"NAME": "", "PORT": "65535", "DEBUG": "false", "LIMIT": "-128", "Ignored": "secret", "-": "secret"}, Settings{Port: 65535, Limit: -128}, ""},
		{source{"PORT": ""}, Settings{}, "config Port: invalid unsigned integer"},
		{source{"PORT": "65536"}, Settings{}, "config Port: invalid unsigned integer"},
		{source{"DEBUG": "secret"}, Settings{}, "config Debug: invalid boolean"},
		{source{"LIMIT": "128"}, Settings{}, "config Limit: invalid integer"},
	} {
		got, err := Load[Settings](tc.input.lookup)
		if tc.failure != "" {
			if got != nil || err == nil || err.Error() != tc.failure {
				t.Fatalf("unexpected failure %v", err)
			}
		} else if err != nil || *got != tc.want {
			t.Fatalf("load %v, %v", got, err)
		}
	}
}

func TestRequiredAndRedaction(t *testing.T) {
	type Settings struct {
		Token string `env:"PRIVATE" default:"demo" validate:"required"`
	}
	for _, fn := range []Lookup{source{"PRIVATE": ""}.lookup, func(string) (string, bool) { panic("secret") }} {
		got, err := Load[Settings](fn)
		if got != nil || err == nil || (err.Error() != "config Token: required" && err.Error() != "config Token: invalid lookup or validation rule") {
			t.Fatalf("unsafe failure: %v", err)
		}
	}
	type Bad struct {
		Value string `env:"PRIVATE" validate:"unknown_secret"`
	}
	if _, err := Load[Bad](source{}.lookup); err == nil || err.Error() != "config Bad: invalid lookup or validation rule" {
		t.Fatal(err)
	}
}

func TestDefaultLookup(t *testing.T) {
	type Settings struct {
		Path string `env:"PATH"`
	}
	got, err := Load[Settings](nil)
	if err != nil || got.Path != os.Getenv("PATH") {
		t.Fatal("lookup mismatch")
	}
}
