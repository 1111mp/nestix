// Package appconfig loads application settings independently of the CLI.
package appconfig

import (
	"os"
	"reflect"
	"strconv"
	"strings"

	"github.com/go-playground/validator/v10"
)

// Lookup reports the value and presence of a key. As the first parameter of
// a provider it is supplied by the application, defaulting to os.LookupEnv.
type Lookup func(string) (string, bool)

// Error describes a configuration failure without retaining the source value.
type Error struct {
	Field  string
	Reason string
}

func (e *Error) Error() string {
	if e.Field == "" {
		return "config: " + e.Reason
	}
	return "config " + e.Field + ": " + e.Reason
}

// Load fills a fresh struct, including nested value structs, from explicit env tags, falling back to
// default tags only for missing keys. Validation uses validator's validate
// tags. Errors never include values, environment keys or raw parser errors.
func Load[T any](lookup Lookup) (result *T, err error) {
	if lookup == nil {
		lookup = os.LookupEnv
	}
	dst := new(T)
	v := reflect.ValueOf(dst).Elem()
	if v.Kind() != reflect.Struct {
		return nil, &Error{Reason: "expected struct"}
	}
	field := ""
	// Validator panics on malformed rules. A lookup can also panic with
	// sensitive data. Never pass the panic value to Fx.
	defer func() {
		if recover() != nil {
			result = nil
			err = &Error{field, "invalid lookup or validation rule"}
		}
	}()
	if err := fill(v, "", lookup, &field); err != nil {
		return nil, err
	}
	field = v.Type().Name()
	if err := validator.New().Struct(dst); err != nil {
		if failures, ok := err.(validator.ValidationErrors); ok {
			failure := failures[0]
			reason := "validation failed"
			if failure.Tag() == "required" {
				reason = "required"
			}
			return nil, &Error{strings.TrimPrefix(failure.StructNamespace(), field+"."), reason}
		}
		return nil, &Error{field, "validation failed"}
	}
	return dst, nil
}

func fill(v reflect.Value, prefix string, lookup Lookup, field *string) error {
	for i := 0; i < v.NumField(); i++ {
		f := v.Type().Field(i)
		key, ok := f.Tag.Lookup("env")
		if !ok && f.IsExported() && !f.Anonymous && f.Type.Kind() == reflect.Struct {
			if err := fill(v.Field(i), prefix+f.Name+".", lookup, field); err != nil {
				return err
			}
			continue
		}
		if !ok || key == "-" {
			continue
		}
		*field = prefix + f.Name
		if key == "" || !f.IsExported() || f.Anonymous {
			return &Error{*field, "invalid env field"}
		}
		value, found := lookup(key)
		if !found {
			value, found = f.Tag.Lookup("default")
		}
		if err := assign(v.Field(i), value, found); err != "" {
			return &Error{*field, err}
		}
	}
	return nil
}

func assign(v reflect.Value, raw string, found bool) string {
	switch v.Kind() {
	case reflect.String:
		if found {
			v.SetString(raw)
		}
	case reflect.Bool:
		if found {
			b, err := strconv.ParseBool(raw)
			if err != nil {
				return "invalid boolean"
			}
			v.SetBool(b)
		}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if found {
			n, err := strconv.ParseInt(raw, 10, v.Type().Bits())
			if err != nil {
				return "invalid integer"
			}
			v.SetInt(n)
		}
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if found {
			n, err := strconv.ParseUint(raw, 10, v.Type().Bits())
			if err != nil {
				return "invalid unsigned integer"
			}
			v.SetUint(n)
		}
	default:
		return "unsupported type"
	}
	return ""
}
