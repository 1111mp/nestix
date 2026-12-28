package appconfig

import (
	"errors"
	"os"
	"reflect"

	"github.com/1111mp/nestix/internal/declaration"
	"github.com/joho/godotenv"
)

// Option changes how ForRoot reads the application's environment file.
type Option func(*fileSource)

type fileSource struct {
	path     string
	optional bool
	disabled bool
}

// WithEnvFile requires a specific file instead of the optional .env.
func WithEnvFile(path string) Option {
	return func(f *fileSource) { *f = fileSource{path: path} }
}

// WithoutEnvFile disables file loading. Lookup and default tags still apply.
func WithoutEnvFile() Option {
	return func(f *fileSource) { *f = fileSource{disabled: true} }
}

// ForRoot registers *T in the root module's Imports. Each application loads
// and validates its own value before listening. Lookup takes precedence over
// the working directory's .env, then field defaults. File options apply in order.
func ForRoot[T any](options ...Option) declaration.Module {
	file := fileSource{path: ".env", optional: true}
	for _, option := range options {
		option(&file)
	}
	load := func(lookup Lookup) (*T, error) {
		if file.disabled {
			return Load[T](lookup)
		}
		data, err := os.ReadFile(file.path)
		if err != nil {
			if file.optional && errors.Is(err, os.ErrNotExist) {
				return Load[T](lookup)
			}
			return nil, &Error{Reason: "cannot read environment file"}
		}
		values, err := godotenv.UnmarshalBytes(data)
		// godotenv also returns an empty key for a line without a separator.
		if _, empty := values[""]; err != nil || empty {
			return nil, &Error{Reason: "invalid environment file"}
		}
		if lookup == nil {
			lookup = os.LookupEnv
		}
		return Load[T](func(key string) (string, bool) {
			if v, ok := lookup(key); ok {
				return v, true
			}
			v, ok := values[key]
			return v, ok
		})
	}
	return declaration.Module{Global: true, Providers: []any{load}, Exports: []any{reflect.TypeFor[*T]()}}
}
