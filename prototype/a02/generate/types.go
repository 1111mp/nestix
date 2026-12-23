package generate

import (
	"fmt"
	"go/types"
	"reflect"
	"strings"

	"golang.org/x/tools/go/packages"
)

func named(t types.Type) *types.Named {
	n, _ := types.Unalias(t).(*types.Named)
	return n
}

func validate(root string, p *packages.Package, r endpoint) error {
	sig := p.TypesInfo.Defs[r.fn.Name].Type().(*types.Signature)
	bad := fmt.Errorf("%s: %s invalid signature; use func (c *Controller) Get(ctx context.Context, in Input) (User, error) with a local struct Input", r.at, r.handler)
	recv := sig.Recv().Type()
	if ptr, ok := recv.(*types.Pointer); ok {
		recv = ptr.Elem()
	}
	controller, ok := p.Types.Scope().Lookup("Controller").(*types.TypeName)
	if !ok || !r.fn.Name.IsExported() || !types.Identical(recv, controller.Type()) || sig.Variadic() || sig.Params().Len() != 2 || sig.Results().Len() != 2 {
		return bad
	}
	ctx := named(sig.Params().At(0).Type())
	in := named(sig.Params().At(1).Type())
	if ctx == nil || ctx.Obj().Pkg() == nil || ctx.Obj().Pkg().Path() != "context" || ctx.Obj().Name() != "Context" || in == nil || in.Obj().Pkg() != p.Types || !types.Identical(sig.Results().At(1).Type(), types.Universe.Lookup("error").Type()) {
		return bad
	}
	dto, ok := in.Underlying().(*types.Struct)
	if !ok {
		return bad
	}
	if !jsonType(sig.Results().At(0).Type(), map[types.Type]bool{}) {
		return fmt.Errorf("%s: result cannot be JSON encoded; return (User, error)", r.at)
	}
	return fields(root, p, r, dto)
}

// Static screen for unsupported JSON shapes. Values behind interfaces, cycles
// and custom encoding failures still need a runtime error boundary.
func jsonType(t types.Type, seen map[types.Type]bool) bool {
	if seen[t] {
		return true
	}
	seen[t] = true
	if m, _, _ := types.LookupFieldOrMethod(t, false, nil, "MarshalJSON"); m != nil {
		if fn, ok := m.(*types.Func); ok {
			sig := fn.Signature()
			if sig.Params().Len() == 0 && sig.Results().Len() == 2 && types.Identical(sig.Results().At(0).Type(), types.NewSlice(types.Typ[types.Byte])) && types.Identical(sig.Results().At(1).Type(), types.Universe.Lookup("error").Type()) {
				return true
			}
		}
	}
	switch v := t.Underlying().(type) {
	case *types.Basic:
		return v.Info()&(types.IsBoolean|types.IsString|types.IsInteger|types.IsFloat) != 0
	case *types.Pointer:
		return jsonType(v.Elem(), seen)
	case *types.Slice:
		return jsonType(v.Elem(), seen)
	case *types.Array:
		return jsonType(v.Elem(), seen)
	case *types.Map:
		key, ok := v.Key().Underlying().(*types.Basic)
		return ok && key.Info()&(types.IsString|types.IsInteger) != 0 && jsonType(v.Elem(), seen)
	case *types.Interface:
		return true
	case *types.Struct:
		for i := 0; i < v.NumFields(); i++ {
			f := v.Field(i)
			if f.Exported() && reflect.StructTag(v.Tag(i)).Get("json") != "-" && !jsonType(f.Type(), seen) {
				return false
			}
		}
		return true
	}
	return false
}

func fields(root string, p *packages.Package, r endpoint, dto *types.Struct) error {
	missing := map[string]bool{}
	for _, part := range strings.Split(r.path, "/") {
		if strings.HasPrefix(part, ":") {
			missing[part[1:]] = true
		}
	}
	seen := map[string]string{}
	for i := 0; i < dto.NumFields(); i++ {
		f := dto.Field(i)
		at := location(root, p, f.Pos())
		t := f.Type()
		if ptr, ok := types.Unalias(t).(*types.Pointer); ok {
			t = ptr.Elem()
		}
		base, ok := t.Underlying().(*types.Basic)
		if !f.Exported() || f.Embedded() || !ok || base.Info()&(types.IsInteger|types.IsString|types.IsBoolean) == 0 {
			return fmt.Errorf("%s: %s must be an exported, flat scalar or pointer, e.g. ID string", at, f.Name())
		}
		tag := reflect.StructTag(dto.Tag(i))
		source, key := "", ""
		for _, s := range []string{"uri", "form", "json"} {
			if val, ok := tag.Lookup(s); ok {
				if source != "" {
					return fmt.Errorf("%s: %s mixes sources; keep one tag such as uri:%q", at, f.Name(), "id")
				}
				source = s
				key, _, _ = strings.Cut(val, ",")
			}
		}
		if key == "" || key == "-" || source == "form" && r.method != "GET" || source == "json" && r.method != "POST" {
			return fmt.Errorf("%s: invalid source for %s on %s; use uri for path, form for GET, json for POST", at, f.Name(), r.method)
		}
		if source != "uri" && missing[key] {
			return fmt.Errorf("%s: %s matches a path placeholder; use uri:%q", at, f.Name(), key)
		}
		if prev, ok := seen[key]; ok {
			return fmt.Errorf("%s: duplicate field %q at %s; use distinct keys", at, key, prev)
		}
		seen[key] = at
		if source == "uri" {
			if !missing[key] {
				return fmt.Errorf("%s: %s does not match %s; use uri matching the path placeholder", at, f.Name(), r.path)
			}
			delete(missing, key)
		}
	}
	for _, part := range strings.Split(r.path, "/") {
		if strings.HasPrefix(part, ":") && missing[part[1:]] {
			return fmt.Errorf("%s: %s missing field with uri:%q", r.at, r.path, part[1:])
		}
	}
	return nil
}
