package appconfig

import (
	"os"
	"testing"
)

type rootSettings struct {
	DB struct {
		Host    string `env:"NESTIX_TEST_HOST" default:"localhost" validate:"required"`
		Port    int    `env:"NESTIX_TEST_PORT" default:"5432" validate:"min=1"`
		Ignored string
	}
}

func TestRootSources(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("NESTIX_TEST_HOST", "system")
	load := func(opts ...Option) func(Lookup) (*rootSettings, error) {
		return ForRoot[rootSettings](opts...).Providers[0].(func(Lookup) (*rootSettings, error))
	}
	write := func(path, data string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	check := func(loader func(Lookup) (*rootSettings, error), lookup Lookup, host string, port int, failure string) {
		t.Helper()
		got, err := loader(lookup)
		if failure != "" {
			if got != nil || err == nil || err.Error() != failure {
				t.Fatalf("expected %s, got %v", failure, err)
			}
			return
		}
		if err != nil || got.DB.Host != host || got.DB.Port != port || got.DB.Ignored != "" {
			t.Fatalf("got %+v, %v", got, err)
		}
	}
	defaultLoad := load()
	missing := source{}.lookup
	check(defaultLoad, missing, "localhost", 5432, "")
	check(load(WithEnvFile(".env")), missing, "", 0, "config: cannot read environment file")
	write(".env", "export NESTIX_TEST_HOST='file host' # value\nNESTIX_TEST_PORT=3306\nIgnored=secret\n")
	check(defaultLoad, missing, "file host", 3306, "")
	t.Setenv("NESTIX_TEST_PORT", "1234")
	check(defaultLoad, nil, "system", 1234, "")
	check(defaultLoad, source{"NESTIX_TEST_HOST": "custom"}.lookup, "custom", 3306, "")
	check(defaultLoad, source{"NESTIX_TEST_HOST": ""}.lookup, "", 0, "config DB.Host: required")
	check(defaultLoad, source{"NESTIX_TEST_PORT": "secret"}.lookup, "", 0, "config DB.Port: invalid integer")
	check(defaultLoad, source{"NESTIX_TEST_PORT": "0"}.lookup, "", 0, "config DB.Port: validation failed")
	write("other.env", "NESTIX_TEST_HOST=other")
	check(load(WithEnvFile("other.env")), missing, "other", 5432, "")
	for _, bad := range []string{"NESTIX_TEST_HOST=\"secret", "secret", "bad!key=secret"} {
		write(".env", bad)
		check(defaultLoad, missing, "", 0, "config: invalid environment file")
	}
	check(load(WithoutEnvFile()), missing, "localhost", 5432, "")
	// Direct Load keeps its existing lookup-only contract.
	check(Load[rootSettings], missing, "localhost", 5432, "")
	if os.Getenv("NESTIX_TEST_HOST") != "system" {
		t.Fatal("file loading mutated process environment")
	}
}
