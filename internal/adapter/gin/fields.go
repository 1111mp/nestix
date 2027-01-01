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
	once          sync.Once
	hasJSON       bool
	hasValidation bool
	queryStrings  []stringField
	paths         []stringField
	query, uri    projection
	form          projection
}

// Only built-in strings without binding options can bypass Gin's parsers.
// If any field needs the general mapper, keep the entire original order.
type stringField struct {
	index int
	name  string
}

func (p *fieldPlan) planStrings(t reflect.Type) bool {
	var queries, paths []stringField
	for i := range t.NumField() {
		f := t.Field(i)
		if !f.IsExported() || f.Anonymous || f.Type != reflect.TypeFor[string]() {
			return false
		}
		name := f.Tag.Get("query")
		query := name != "" && name != "-"
		if !query {
			name = f.Tag.Get("uri")
			if name == "-" {
				continue
			}
			if name == "" {
				continue
			}
		}
		if strings.Contains(name, ",") {
			return false
		}
		if query {
			queries = append(queries, stringField{i, name})
		} else {
			paths = append(paths, stringField{i, name})
		}
	}
	p.queryStrings, p.paths = queries, paths
	return len(queries)+len(paths) > 0
}

func singleQueryPair(raw string) (key, value string, err error) {
	// ParseQuery counts both "" and a single pair as one parameter.
	// Preserve Go's configurable parameter limit even on this path.
	if _, err = url.ParseQuery(""); err != nil {
		return
	}
	key, value, _ = strings.Cut(raw, "=")
	if key, err = url.QueryUnescape(key); err == nil {
		value, err = url.QueryUnescape(value)
	}
	return
}

func (p *fieldPlan) bindStrings(c *gin.Context, dst reflect.Value) error {
	if len(p.queryStrings) > 0 {
		var key, value string
		var values url.Values
		var err error
		raw := c.Request.URL.RawQuery
		// Bound the extra scans. Keep lists and invalid separators on ParseQuery.
		if len(raw) <= 64 && !strings.Contains(raw, "&") && !strings.Contains(raw, ";") {
			key, value, err = singleQueryPair(raw)
		} else {
			values, err = url.ParseQuery(raw)
		}
		if err != nil {
			return err
		}
		for _, f := range p.queryStrings {
			// Missing query values clear JSON input. Get takes the first value.
			v := ""
			if values != nil {
				v = values.Get(f.name)
			} else if f.name == key {
				v = value
			}
			dst.Field(f.index).SetString(v)
		}
	}
	if len(c.Params) == 0 {
		return nil
	}
	for _, f := range p.paths {
		// The old URI map kept the last duplicate and left absent fields intact.
		for i := len(c.Params) - 1; i >= 0; i-- {
			if param := c.Params[i]; param.Key == f.name {
				dst.Field(f.index).SetString(param.Value)
				break
			}
		}
	}
	return nil
}

type projection struct {
	typ     reflect.Type
	indices []int
}

func jsonInput(t reflect.Type, seen map[reflect.Type]bool) bool {
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct || seen[t] {
		return false
	}
	seen[t] = true
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name == "-" {
			continue
		}
		if f.IsExported() {
			if _, ok := f.Tag.Lookup("json"); ok {
				return true
			}
		}
		if f.Anonymous && jsonInput(f.Type, seen) {
			return true
		}
	}
	return false
}

func (p *fieldPlan) prepare(t reflect.Type) {
	p.once.Do(func() {
		p.hasJSON = jsonInput(t, make(map[reflect.Type]bool))
		if t.Kind() == reflect.Struct {
			var fields []reflect.StructField
			for i := 0; i < t.NumField(); i++ {
				f := t.Field(i)
				name, _, _ := strings.Cut(f.Tag.Get("form"), ",")
				if f.IsExported() && name != "" && name != "-" {
					fields = append(fields, reflect.StructField{Name: f.Name, Type: f.Type, Tag: f.Tag})
					p.form.indices = append(p.form.indices, i)
				}
			}
			if len(fields) > 0 {
				p.form.typ = reflect.StructOf(fields)
			}
		}
		p.hasValidation = hasValidation(t, make(map[reflect.Type]bool))
		p.init(t)
	})
}

func (p *fieldPlan) init(t reflect.Type) {
	if t.Kind() != reflect.Struct || p.planStrings(t) {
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
		} else if name, _, _ := strings.Cut(f.Tag.Get("uri"), ","); name != "" && name != "-" {
			uri = append(uri, field)
			p.uri.indices = append(p.uri.indices, i)
		}
	}
	if len(query) != 0 {
		p.query.typ = reflect.StructOf(query)
	}
	if len(uri) != 0 {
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
	p.prepare(dst.Type())
	if len(p.queryStrings)+len(p.paths) > 0 {
		return p.bindStrings(c, dst)
	}
	if p.query.typ != nil {
		values, err := url.ParseQuery(c.Request.URL.RawQuery)
		if err != nil {
			return err
		}
		if err := p.query.bind(dst, values, "query"); err != nil {
			return err
		}
	}
	if p.uri.typ == nil {
		return nil
	}
	params := make(map[string][]string, len(c.Params))
	for _, param := range c.Params {
		params[param.Key] = []string{param.Value}
	}
	return p.uri.bind(dst, params, "uri")
}
