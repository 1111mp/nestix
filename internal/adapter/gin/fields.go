package gin

import (
	"net/url"
	"reflect"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
)

// Gin falls back to Go field names for untagged fields. Project disjoint
// structs so even an explicitly allowed key cannot write a second field.
// A route has one input type. Cache only its metadata, never request values.
type fieldPlan struct {
	once       sync.Once
	query, uri projection
}

type projection struct {
	typ     reflect.Type
	indices []int
}

func (p *fieldPlan) init(t reflect.Type) {
	if t.Kind() != reflect.Struct {
		return
	}
	var query, uri []reflect.StructField
	for i := range t.NumField() {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}
		name, _, _ := strings.Cut(f.Tag.Get("query"), ",")
		field := reflect.StructField{Name: f.Name, Type: f.Type, Tag: f.Tag}
		if name != "" && name != "-" {
			query = append(query, field)
			p.query.indices = append(p.query.indices, i)
		} else if f.Tag.Get("uri") != "-" {
			uri = append(uri, field)
			p.uri.indices = append(p.uri.indices, i)
		}
	}
	if len(query) != 0 {
		p.query.typ = reflect.StructOf(query)
		p.uri.typ = reflect.StructOf(uri)
	}
}

func (p *projection) bind(dst reflect.Value, values map[string][]string, tag string) error {
	src := reflect.New(p.typ)
	// Missing query keys must stay zero even if JSON supplied a value.
	// URI binding preserves JSON fields unless a path parameter overrides them.
	if tag == "uri" {
		for i, index := range p.indices {
			src.Elem().Field(i).Set(dst.Field(index))
		}
	}
	if err := binding.MapFormWithTag(src.Interface(), values, tag); err != nil {
		return err
	}
	for i, index := range p.indices {
		dst.Field(index).Set(src.Elem().Field(i))
	}
	return nil
}

func (p *fieldPlan) bind(c *gin.Context, in any) error {
	dst := reflect.ValueOf(in).Elem()
	// A zero-field struct has no binding targets. Avoid building the URI
	// map even on parameterized routes. Pipes and validation still run.
	if dst.Kind() == reflect.Struct && dst.NumField() == 0 {
		return nil
	}
	p.once.Do(func() { p.init(dst.Type()) })
	if p.query.typ != nil {
		values, err := url.ParseQuery(c.Request.URL.RawQuery)
		if err != nil {
			return err
		}
		if err := p.query.bind(dst, values, "query"); err != nil {
			return err
		}
	}
	params := make(map[string][]string, len(c.Params))
	for _, param := range c.Params {
		params[param.Key] = []string{param.Value}
	}
	if p.query.typ == nil {
		return binding.MapFormWithTag(in, params, "uri")
	}
	return p.uri.bind(dst, params, "uri")
}

func validateInput(in any) error {
	if binding.Validator == nil {
		return nil
	}
	return binding.Validator.ValidateStruct(in)
}
