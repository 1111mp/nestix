package server

import (
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/url"
	"reflect"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
)

type field struct {
	index int
	key   string
}

type inputPlan struct {
	path, query []field
	body        map[string]int
	names       map[string]string
}

func planInput(method string, typ reflect.Type) (*inputPlan, error) {
	p := &inputPlan{body: make(map[string]int), names: make(map[string]string)}
	if typ.Kind() != reflect.Struct {
		return nil, fmt.Errorf("expected struct input, got %v", typ)
	}
	for i := 0; i < typ.NumField(); i++ {
		f := typ.Field(i)
		for _, source := range []string{"uri", "form", "json"} {
			tag, ok := f.Tag.Lookup(source)
			if !ok {
				continue
			}
			key, _, _ := strings.Cut(tag, ",")
			if _, exists := p.names[f.Name]; exists || key == "" || key == "-" || !f.IsExported() {
				return nil, fmt.Errorf("invalid source on %s", f.Name)
			}
			p.names[f.Name] = key
			switch {
			case source == "uri":
				p.path = append(p.path, field{i, key})
			case source == "form" && method == "GET":
				p.query = append(p.query, field{i, key})
			case source == "json" && method == "POST":
				p.body[key] = i
			default:
				return nil, fmt.Errorf("unsupported %s on %s", source, method)
			}
		}
		if p.names[f.Name] == "" {
			return nil, fmt.Errorf("missing source on %s", f.Name)
		}
	}
	return p, nil
}

func setScalar(v reflect.Value, text string) bool {
	if v.Kind() == reflect.Pointer {
		v.Set(reflect.New(v.Type().Elem()))
		v = v.Elem()
	}
	switch v.Kind() {
	case reflect.String:
		v.SetString(text)
	case reflect.Bool:
		n, err := strconv.ParseBool(text)
		if err != nil {
			return false
		}
		v.SetBool(n)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n, err := strconv.ParseInt(text, 10, v.Type().Bits())
		if err != nil {
			return false
		}
		v.SetInt(n)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		n, err := strconv.ParseUint(text, 10, v.Type().Bits())
		if err != nil {
			return false
		}
		v.SetUint(n)
	default:
		return false
	}
	return true
}

// Read keys before values. Decoding directly into the DTO would accept
// case-insensitive aliases and silently overwrite repeated fields.
func (p *inputPlan) decodeJSON(r io.Reader, v reflect.Value) (string, bool) {
	dec := json.NewDecoder(r)
	tok, err := dec.Token()
	if err != nil || tok != json.Delim('{') {
		return "", false
	}
	seen := make(map[string]bool)
	for dec.More() {
		tok, err := dec.Token()
		key, ok := tok.(string)
		idx, declared := p.body[key]
		if err != nil || !ok || !declared {
			return "", false
		}
		if seen[key] {
			return key, false
		}
		seen[key] = true
		dst := v.Field(idx)
		var raw json.RawMessage
		if dec.Decode(&raw) != nil || (string(raw) == "null" && dst.Kind() != reflect.Pointer) || json.Unmarshal(raw, dst.Addr().Interface()) != nil {
			return key, false
		}
	}
	tok, err = dec.Token()
	if err != nil || tok != json.Delim('}') {
		return "", false
	}
	_, err = dec.Token()
	return "", err == io.EOF
}

func (p *inputPlan) bind(c *gin.Context, in any) bool {
	v := reflect.ValueOf(in).Elem()
	for _, f := range p.path {
		s, ok := c.Params.Get(f.key)
		if !ok || !setScalar(v.Field(f.index), s) {
			return invalid(c, f.key)
		}
	}
	if len(p.query) > 0 {
		values, err := url.ParseQuery(c.Request.URL.RawQuery)
		if err != nil {
			return invalid(c, "")
		}
		for _, f := range p.query {
			if xs, ok := values[f.key]; ok && (len(xs) != 1 || !setScalar(v.Field(f.index), xs[0])) {
				return invalid(c, f.key)
			}
		}
	}
	if len(p.body) > 0 {
		media, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
		if err != nil || media != "application/json" {
			respondError(c, 415, "UNSUPPORTED_MEDIA_TYPE", "")
			return false
		}
		if key, ok := p.decodeJSON(c.Request.Body, v); !ok {
			return invalid(c, key)
		}
	} else if c.Request.Method == "POST" && c.Request.ContentLength != 0 {
		// An input with no body fields may not receive undeclared keys.
		if key, ok := p.decodeJSON(c.Request.Body, v); !ok {
			return invalid(c, key)
		}
	}
	if err := binding.Validator.ValidateStruct(in); err != nil {
		issues, ok := err.(validator.ValidationErrors)
		if !ok {
			Fail(c, err)
			return false
		}
		fields := make([]string, 0, len(issues))
		for _, issue := range issues {
			fields = append(fields, p.names[issue.StructField()])
		}
		message := ""
		if len(issues) == 1 && issues[0].Tag() == "gt" && issues[0].Param() == "0" {
			message = fields[0] + " must be positive"
		}
		respondError(c, 400, "INVALID_ARGUMENT", message, fields...)
		return false
	}
	return true
}
