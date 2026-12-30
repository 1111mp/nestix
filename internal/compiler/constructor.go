package compiler

import (
	"fmt"
	"go/ast"
	"go/types"
	"reflect"
	"slices"
	"strings"
)

func (m *Module) constructor(item ast.Expr, provider bool) (*Constructor, error) {
	p := m.Package
	c := &Constructor{Module: m, Pos: p.Fset.Position(item.Pos())}
	if f, ok := object(p, item).(*types.Func); ok && f.Pkg() != nil && f.Parent() == f.Pkg().Scope() {
		c.Func = f
		return c.signature(f.Signature(), f.FullName(), provider)
	}

	lit, ok := ast.Unparen(item).(*ast.CompositeLit)
	if !ok {
		return nil, fmt.Errorf("expected package function or empty struct marker T{} (not &T{})")
	}
	obj, _ := object(p, lit.Type).(*types.TypeName)
	if len(lit.Elts) != 0 {
		return nil, fmt.Errorf("expected empty struct marker T{}")
	}
	return c.automatic(obj)
}

func (c *Constructor) automatic(obj *types.TypeName) (*Constructor, error) {
	if obj == nil || obj.IsAlias() || obj.Pkg() != c.Module.Package.Types || !obj.Exported() {
		return nil, fmt.Errorf("expected local exported non-generic struct T{} (no aliases)")
	}
	return c.structConstructor(obj)
}

// The caller validates the declaration's visibility and registration policy.
func (c *Constructor) structConstructor(obj *types.TypeName) (*Constructor, error) {
	p := c.Module.Package
	named, ok := obj.Type().(*types.Named)
	if !ok || named.TypeParams().Len() != 0 {
		return nil, fmt.Errorf("expected non-generic named type T{}")
	}
	st, ok := named.Underlying().(*types.Struct)
	if !ok {
		return nil, fmt.Errorf("expected empty struct marker %s{}", obj.Name())
	}
	c.Result = types.NewPointer(named)
	for i := 0; i < st.NumFields(); i++ {
		field := st.Field(i)
		value, marked := reflect.StructTag(st.Tag(i)).Lookup("inject")
		if !marked {
			continue
		}
		if field.Embedded() || !field.Exported() || value != "" {
			return nil, fmt.Errorf("%s: %s.%s: inject requires a named, exported, non-embedded field and an empty tag value", p.Fset.Position(field.Pos()), obj.Name(), field.Name())
		}
		c.Params = append(c.Params, field)
	}
	return c, nil
}

func (c *Constructor) name() string {
	if c.Func != nil {
		return c.Func.Name()
	}
	if c.fromSlot {
		return c.Result.String()
	}
	t, _ := receiver(c.Result)
	return t.Obj().Name()
}

// expression emits a typed constructor so Fx handles both forms identically.
func (c *Constructor) expression(q types.Qualifier) (string, error) {
	if c.Func != nil {
		if pkg := q(c.Func.Pkg()); pkg != "" {
			if !c.Func.Exported() {
				return "", fmt.Errorf("%s: constructor %s must be exported for generation", c.Pos, c.Func.FullName())
			}
			return pkg + "." + c.Func.Name(), nil
		}
		return c.Func.Name(), nil
	}
	typ := types.TypeString(c.Result.(*types.Pointer).Elem(), q)
	var params, fields []string
	for i, f := range c.Params {
		// A public field may still expose an unnameable private type.
		t := f.Type()
		for {
			ptr, ok := t.(*types.Pointer)
			if !ok {
				break
			}
			t = ptr.Elem()
		}
		if named, ok := t.(interface{ Obj() *types.TypeName }); ok {
			obj := named.Obj()
			if obj.Pkg() != nil && !obj.Exported() && q(obj.Pkg()) != "" {
				return "", fmt.Errorf("%s: %s -> %s.%s: private dependency %s requires a handwritten constructor", c.Module.Package.Fset.Position(f.Pos()), c.label(), c.name(), f.Name(), f.Type())
			}
		}
		params = append(params, fmt.Sprintf("d%d %s", i, types.TypeString(f.Type(), q)))
		fields = append(fields, fmt.Sprintf("%s:d%d", f.Name(), i))
	}
	return fmt.Sprintf("func(%s)*%s{return &%s{%s}}", strings.Join(params, ","), typ, typ, strings.Join(fields, ",")), nil
}

// Generate a typed invocation only when every type can safely be named.
// Keep New as the sole constructor, including when an assembly replaces it.
// Handwritten factories may expose private types from other packages.
func (c *Constructor) directCall(q types.Qualifier) string {
	if len(c.Params) > 4 {
		return ""
	}
	if c.Func != nil {
		sig := c.Func.Signature()
		if sig.Params().Len() != len(c.Params) || sig.Results().Len() != 1 {
			return ""
		}
	}
	visible := func(t types.Type) bool {
		ptr, ok := t.(*types.Pointer)
		if !ok {
			return false
		}
		n, ok := ptr.Elem().(*types.Named)
		return ok && n.Obj().Exported() && n.TypeArgs().Len() == 0 &&
			(c.Func == nil || n.Obj().Pkg() == c.Func.Pkg())
	}
	if !visible(c.Result) {
		return ""
	}
	for _, p := range c.Params {
		if !visible(p.Type()) {
			return ""
		}
	}
	var params, args []string
	for i, p := range c.Params {
		typ := types.TypeString(p.Type(), q)
		params = append(params, typ)
		args = append(args, fmt.Sprintf("deps[%d].(%s)", i, typ))
	}
	signature := fmt.Sprintf("func(%s)%s", strings.Join(params, ","), types.TypeString(c.Result, q))
	return fmt.Sprintf("DirectType:(%[1]s)(nil),Direct:func(fn any,deps [4]any)any{return fn.(%[1]s)(%[2]s)}", signature, strings.Join(args, ","))
}

func (c *Constructor) signature(sig *types.Signature, name string, provider bool) (*Constructor, error) {
	results := sig.Results()
	fallible := provider && results.Len() == 2 && types.Identical(results.At(1).Type(), types.Universe.Lookup("error").Type())
	if (results.Len() != 1 && !fallible) || sig.Variadic() || sig.TypeParams().Len() != 0 {
		want := "one result"
		if provider {
			want += " or (T, error)"
		}
		return nil, fmt.Errorf("%s: expected non-variadic constructor with %s", name, want)
	}

	c.Result = results.At(0).Type()
	c.Params = slices.Collect(sig.Params().Variables())
	// The application supplies appconfig.Lookup directly through Fx. It
	// has no module edge or generated index in either layout.
	if provider && len(c.Params) > 0 {
		if n, ok := types.Unalias(c.Params[0].Type()).(*types.Named); ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == framework+"/appconfig" && n.Obj().Name() == "Lookup" {
			c.Params = c.Params[1:]
			c.paramOffset = 1
		}
	}
	return c, nil
}
