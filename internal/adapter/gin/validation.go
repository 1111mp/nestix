package gin

import (
	"reflect"
	"strings"
	"sync"

	"github.com/1111mp/nestix/route"
	"github.com/go-playground/validator/v10"
)

// Each built engine owns its validator. No Gin global configuration is used.
type inputValidator struct {
	once   sync.Once
	engine *validator.Validate
}

func hasValidation(t reflect.Type, seen map[reflect.Type]bool) bool {
	if seen[t] {
		return false
	}
	seen[t] = true
	switch t.Kind() {
	case reflect.Pointer, reflect.Slice, reflect.Array:
		return hasValidation(t.Elem(), seen)
	case reflect.Map:
		return hasValidation(t.Key(), seen) || hasValidation(t.Elem(), seen)
	case reflect.Struct:
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			if !f.IsExported() && !f.Anonymous {
				continue
			}
			tag := f.Tag.Get("binding")
			if tag == "-" {
				continue
			}
			if strings.TrimSpace(tag) != "" || hasValidation(f.Type, seen) {
				return true
			}
		}
	}
	return false
}

func (v *inputValidator) validate(in any, tags bool) error {
	if tags {
		v.once.Do(func() { v.engine = validator.New(); v.engine.SetTagName("binding") })
		if err := v.engine.Struct(in); err != nil {
			return &route.Error{Status: 400, Code: "INVALID_ARGUMENT"}
		}
	}
	if custom, ok := in.(route.Validator); ok {
		return custom.Validate()
	}
	return nil
}
