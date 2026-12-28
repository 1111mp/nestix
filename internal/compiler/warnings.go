package compiler

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"reflect"
	"slices"
	"strings"
	"sync"

	"github.com/go-playground/validator/v10"
	"golang.org/x/tools/go/packages"
)

// Only advise on reachable registrations. Never change resolution or emission.
func (g *Graph) checkWarnings(pkgs map[*types.Package]*packages.Package, routes map[*Constructor][]endpoint) {
	var fields []*types.Var
	uses := make(map[*types.Var][]endpoint)
	tags := make(map[*types.Var]reflect.StructTag)
	controllers := make(map[*types.Named]bool)
	for _, m := range g.Modules {
		for _, c := range m.Controllers {
			t, _ := receiver(c.Result)
			controllers[t] = true
			for _, r := range routes[c] {
				for i := 0; i < r.dto.NumFields(); i++ {
					f := r.dto.Field(i)
					if !f.Exported() {
						continue
					}
					if _, ok := tags[f]; !ok {
						fields = append(fields, f)
						tags[f] = reflect.StructTag(r.dto.Tag(i))
					}
					uses[f] = append(uses[f], r)
				}
			}
		}
	}
	for _, m := range g.Modules {
		for _, c := range m.Providers {
			t, ptr := receiver(c.Result)
			if t == nil || controllers[t] || t.TypeArgs().Len() != 0 {
				continue
			}
			if p := pkgs[t.Obj().Pkg()]; p != nil && len(p.Syntax) != 0 {
				if rs, err := discover(p, t, ptr); err == nil {
					g.warn(fmt.Sprintf("%s: warning: %s in Providers has route %s %s at %s; move the registration to Controllers to expose routes", c.Pos, t.Obj().Name(), rs[0].verb, rs[0].path, rs[0].pos))
				}
			}
		}
	}
	g.checkInjectionTags()

	for _, f := range fields {
		tag := tags[f]
		at := g.entry.Fset.Position(f.Pos())
		if !at.IsValid() {
			at = uses[f][0].pos
		}
		for _, rule := range strings.FieldsFunc(tag.Get("binding"), func(r rune) bool { return r == ',' || r == '|' }) {
			key, _, _ := strings.Cut(rule, "=")
			if g.hints.dynamicRule || g.hints.custom[key] {
				continue
			}
			if suggestion := bindingSuggestion(key); suggestion != "" {
				g.warn(fmt.Sprintf("%s: warning: %s binding rule %q; did you mean %q? Ignore if custom", at, f.Name(), key, suggestion))
			}
		}
		g.checkURI(at, f, tag, uses[f])
	}
}

func (g *Graph) checkInjectionTags() {
	for _, c := range g.Order {
		if c.Func != nil || c.Module.dynamic != nil {
			continue
		}
		t, _ := receiver(c.Result)
		st := t.Underlying().(*types.Struct)
		for i := 0; i < st.NumFields(); i++ {
			f := st.Field(i)
			tag := reflect.StructTag(st.Tag(i))
			if _, ok := tag.Lookup("inject"); ok || !f.Exported() || f.Embedded() {
				continue
			}
			for part := range strings.FieldsSeq(string(tag)) {
				key, _, _ := strings.Cut(part, ":")
				if val, ok := tag.Lookup(key); ok && val == "" && near(key, "inject", false) && len(c.Module.visible(f.Type())) != 0 {
					g.warn(fmt.Sprintf("%s: warning: %s.%s has tag %q; did you mean inject:\"\"?", g.entry.Fset.Position(f.Pos()), c.name(), f.Name(), key))
					break
				}
			}
		}
	}
}

func (g *Graph) checkURI(at token.Position, f *types.Var, tag reflect.StructTag, routes []endpoint) {
	name, _, _ := strings.Cut(tag.Get("uri"), ",")
	if name == "" || name == "-" || g.hints.dynamicPrefix {
		return
	}
	// A shared DTO can intentionally omit a parameter on some routes.
	params := slices.Clone(g.hints.prefix)
	for _, r := range routes {
		for segment := range strings.SplitSeq(r.path, "/") {
			if strings.HasPrefix(segment, ":") && !slices.Contains(params, segment) {
				params = append(params, segment)
			}
		}
	}
	if !slices.Contains(params, ":"+name) {
		r := routes[0]
		hint := "add :" + name + " to the route or remove the unused uri tag"
		if len(params) > 0 {
			hint = fmt.Sprintf("align uri with %v or remove the unused tag", params)
		}
		g.warn(fmt.Sprintf("%s: warning: %s uri %q matches no path parameter (%s %s); %s", at, f.Name(), name, r.verb, r.path, hint))
	}
}

// One ASCII insertion, deletion, substitution or adjacent transposition.
func near(a, b string, swapOnly bool) bool {
	if len(a) < len(b) {
		a, b = b, a
	}
	if len(a)-len(b) > 1 || a == b {
		return false
	}
	i := 0
	for i < len(b) && a[i] == b[i] {
		i++
	}
	if len(a) != len(b) {
		return !swapOnly && a[i+1:] == b[i:]
	}
	return !swapOnly && a[i+1:] == b[i+1:] || i+1 < len(b) && a[i] == b[i+1] && a[i+1] == b[i] && a[i+2:] == b[i+2:]
}

func bindingSuggestion(key string) string {
	for _, rule := range []string{
		"required", "omitempty", "oneof", "email", "numeric", "alphanum", "uuid", "datetime",
		"alpha", "url", "http_url", "boolean", "contains", "startswith", "endswith",
		"required_if", "required_with", "required_without", "min", "max", "len",
	} {
		// Short rule names are ambiguous. Only suggest swapped letters.
		if near(key, rule, len(rule) == 3) {
			if knownRule(key) {
				return ""
			}
			return rule
		}
	}
	return ""
}

var builtinValidator = sync.OnceValue(func() *validator.Validate { return validator.New() })

// validator has no public lookup. Parse only a single candidate with nil
// and omitempty so no rule executes. Unknown names panic during parsing.
func knownRule(key string) (known bool) {
	defer func() {
		if recover() != nil {
			known = false
		}
	}()
	_ = builtinValidator().Var(nil, "omitempty,"+key)
	return true
}

type sourceHints struct {
	custom        map[string]bool
	dynamicRule   bool
	prefix        []string
	dynamicPrefix bool
}

// Collect constants during the existing syntax walk, without running app code.
func (h *sourceHints) record(p *packages.Package, call *ast.CallExpr) {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || len(call.Args) == 0 {
		return
	}
	fn, ok := p.TypesInfo.Uses[sel.Sel].(*types.Func)
	if !ok || fn.Pkg() == nil {
		return
	}
	v := p.TypesInfo.Types[call.Args[0]].Value
	switch sel.Sel.Name {
	case "SetGlobalPrefix":
		if fn.Pkg().Path() != framework {
			return
		}
		if v == nil || v.Kind() != constant.String {
			h.dynamicPrefix = true
			return
		}
		for part := range strings.SplitSeq(constant.StringVal(v), "/") {
			if strings.HasPrefix(part, ":") {
				h.prefix = append(h.prefix, part)
			}
		}
	case "RegisterAlias", "RegisterValidation", "RegisterValidationCtx":
		if fn.Pkg().Path() != "github.com/go-playground/validator/v10" {
			return
		}
		if v == nil || v.Kind() != constant.String {
			h.dynamicRule = true
			return
		}
		if h.custom == nil {
			h.custom = make(map[string]bool)
		}
		h.custom[constant.StringVal(v)] = true
	}
}
