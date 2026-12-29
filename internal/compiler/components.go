package compiler

import (
	"fmt"
	"go/types"
	"slices"
	"strconv"
	"strings"
)

// Qualified references use the annotation file's imports, including aliases.
// Only an existing visible registration can satisfy a foreign reference.
func (m *Module) componentType(ref componentRef) (*types.TypeName, error) {
	prefix, name, qualified := strings.Cut(ref.Name, ".")
	if !qualified {
		obj, _ := m.Package.Types.Scope().Lookup(prefix).(*types.TypeName)
		return obj, nil
	}
	for _, file := range m.Package.Syntax {
		if m.Package.Fset.Position(file.Pos()).Filename != ref.Pos.Filename {
			continue
		}
		for _, spec := range file.Imports {
			path, _ := strconv.Unquote(spec.Path.Value)
			pkg := m.Package.Imports[path]
			if pkg == nil {
				continue
			}
			alias := pkg.Types.Name()
			if spec.Name != nil {
				alias = spec.Name.Name
			}
			if alias == prefix {
				if obj, ok := pkg.Types.Scope().Lookup(name).(*types.TypeName); ok {
					return obj, nil
				}
			}
		}
	}
	return nil, fmt.Errorf("unknown qualified type %s", ref.Name)
}

type componentCache map[*types.TypeName]*Constructor

// Keep simple names for existing exported interfaces. Qualified names and Go
// type aliases select the exact visible type, never a private implementation.
func (m *Module) component(ref componentRef, cache componentCache) (*Constructor, types.Type, error) {
	obj, err := m.componentType(ref)
	if err != nil {
		return nil, nil, err
	}
	var candidates []*Constructor
	var visible types.Type
	consider := func(t types.Type, c *Constructor) {
		named, _ := receiver(t)
		if named == nil {
			return
		}
		if strings.Contains(ref.Name, ".") || obj != nil && obj.IsAlias() {
			want, _ := receiver(obj.Type())
			if want == nil || !types.Identical(named, want) {
				return
			}
		} else if named.Obj().Name() != ref.Name {
			return
		}
		visible = t
		candidates = append(candidates, c)
	}
	for _, c := range m.Providers {
		consider(c.Result, c)
	}
	for _, child := range m.scope {
		for _, ex := range child.Exports {
			consider(ex.Type, ex.Provider)
		}
	}
	switch len(candidates) {
	case 0:
		if obj == nil || obj.Pkg() != m.Package.Types || obj.IsAlias() || strings.Contains(ref.Name, ".") {
			return nil, nil, fmt.Errorf("missing or invisible provider; register locally or import its exact export")
		}
		if c := cache[obj]; c != nil {
			return c, c.Result, nil
		}
		c, err := (&Constructor{Module: m, Pos: ref.Pos}).automatic(obj)
		if err != nil {
			return nil, nil, err
		}
		if err := c.bindInputs(c.label()); err != nil {
			return nil, nil, err
		}
		cache[obj] = c
		return c, c.Result, nil
	case 1:
		return candidates[0], visible, nil
	default:
		var labels []string
		for _, c := range candidates {
			labels = append(labels, c.label())
		}
		return nil, nil, fmt.Errorf("ambiguous providers: %s", strings.Join(labels, ", "))
	}
}

func implementsGuard(t types.Type) bool {
	obj, _, _ := types.LookupFieldOrMethod(t, false, nil, "CanActivate")
	fn, ok := obj.(*types.Func)
	return ok && guardSignature(fn.Signature())
}

func implementsInterceptor(t types.Type) bool {
	obj, _, _ := types.LookupFieldOrMethod(t, false, nil, "Intercept")
	fn, ok := obj.(*types.Func)
	if !ok {
		return false
	}
	s := fn.Signature()
	p, r := s.Params(), s.Results()
	return !s.Variadic() && p.Len() == 2 && r.Len() == 2 &&
		namedType(p.At(0).Type(), "context", "Context") && namedType(p.At(1).Type(), framework+"/route", "Next") &&
		types.Identical(r.At(0).Type(), types.Universe.Lookup("any").Type()) && types.Identical(r.At(1).Type(), types.Universe.Lookup("error").Type())
}

func implementsPipe(t types.Type) bool {
	obj, _, _ := types.LookupFieldOrMethod(t, false, nil, "Transform")
	fn, ok := obj.(*types.Func)
	if !ok {
		return false
	}
	s := fn.Signature()
	p, r := s.Params(), s.Results()
	return !s.Variadic() && p.Len() == 3 && r.Len() == 1 &&
		namedType(p.At(0).Type(), "context", "Context") &&
		types.Identical(p.At(1).Type(), types.Universe.Lookup("any").Type()) &&
		namedType(p.At(2).Type(), framework+"/route", "ArgumentMetadata") &&
		types.Identical(r.At(0).Type(), types.Universe.Lookup("error").Type())
}

func implementsFilter(t types.Type) bool {
	obj, _, _ := types.LookupFieldOrMethod(t, false, nil, "Catch")
	fn, ok := obj.(*types.Func)
	if !ok {
		return false
	}
	s := fn.Signature()
	p, r := s.Params(), s.Results()
	if s.Variadic() || p.Len() != 2 || r.Len() != 2 {
		return false
	}
	result, ok := types.Unalias(r.At(0).Type()).(*types.Pointer)
	return ok && namedType(result.Elem(), framework+"/route", "Error") && types.Identical(r.At(1).Type(), types.Typ[types.Bool]) &&
		namedType(p.At(0).Type(), "context", "Context") && types.Identical(p.At(1).Type(), types.Universe.Lookup("error").Type())
}

func (g *Graph) bindComponents(routes map[*Constructor][]endpoint) ([]*Constructor, map[*Constructor][]*Constructor, error) {
	order := slices.Clone(g.Order)
	bindings := map[*Constructor][]*Constructor{}
	for _, m := range g.Modules {
		cache := componentCache{}
		for _, controller := range m.Controllers {
			for _, r := range routes[controller] {
				for _, group := range []struct {
					refs                 []componentRef
					annotation, contract string
					valid                func(types.Type) bool
				}{
					{r.guards, "@UseGuards", "route.Guard", implementsGuard},
					{r.interceptors, "@UseInterceptors", "route.HTTPInterceptor", implementsInterceptor},
					{r.pipes, "@UsePipes", "route.PipeTransform", implementsPipe},
					{r.filters, "@UseFilters", "route.ExceptionFilter", implementsFilter},
				} {
					for _, ref := range group.refs {
						before := len(cache)
						c, t, err := m.component(ref, cache)
						if err != nil {
							return nil, nil, fmt.Errorf("%s: %s %s: %w", ref.Pos, group.annotation, ref.Name, err)
						}
						if !group.valid(t) {
							return nil, nil, fmt.Errorf("%s: %s %s does not implement %s", ref.Pos, group.annotation, ref.Name, group.contract)
						}
						if len(cache) > before {
							order = append(order, c)
						}
						bindings[controller] = append(bindings[controller], c)
					}
				}
			}
		}
	}
	return order, bindings, nil
}
