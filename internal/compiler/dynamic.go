package compiler

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/types"
	"slices"

	"golang.org/x/tools/go/packages"
)

// registration locates the already evaluated module in the original declaration.
// Generated nodes use its provider slots, including closures and private functions.
type registration struct {
	index int
	owner string
}

func globalFlag(p *packages.Package, expr ast.Expr) (bool, error) {
	v := p.TypesInfo.Types[expr].Value
	if v == nil || v.Kind() != constant.Bool {
		return false, fmt.Errorf("%s: Global requires a boolean constant", p.Fset.Position(expr.Pos()))
	}
	return constant.BoolVal(v), nil
}

func exportable(t types.Type) bool {
	if t == nil {
		return false
	}
	if types.IsInterface(t) {
		return true
	}
	n, _ := receiver(t)
	return n != nil && n.Obj().Exported()
}

// Keep visibility edges separate from Imports. Only explicit exports cross
// boundaries, and directly importing a global never doubles its providers.
func (g *Graph) visibility() error {
	var globals []*Module
	for _, m := range g.Modules {
		if !m.Global {
			continue
		}
		for _, prev := range globals {
			for _, x := range m.Exports {
				for _, y := range prev.Exports {
					if types.Identical(x.Type, y.Type) {
						return fmt.Errorf("%s: duplicate global export %s in %s and %s at %s\n  hint: keep only one global export for this type", x.Pos, x.Type, m.ID, prev.ID, y.Pos)
					}
				}
			}
		}
		globals = append(globals, m)
	}
	for _, m := range g.Modules {
		m.known = g.Modules
		m.scope = slices.Clone(m.Imports)
		for _, other := range globals {
			if other != m && !slices.Contains(m.Imports, other) {
				m.scope = append(m.scope, other)
			}
		}
	}
	return nil
}

// moduleCall identifies package functions, including explicitly instantiated
// factories with more than one dependency type.
func moduleCall(p *packages.Package, expr ast.Expr) *types.Func {
	call, ok := ast.Unparen(expr).(*ast.CallExpr)
	if !ok {
		return nil
	}
	fun := ast.Unparen(call.Fun)
	switch x := fun.(type) {
	case *ast.IndexExpr:
		fun = x.X
	case *ast.IndexListExpr:
		fun = x.X
	}
	f, _ := object(p, fun).(*types.Func)
	if f == nil || f.Pkg() == nil {
		return nil
	}
	return f
}

func modulePlacement(p *packages.Package, expr ast.Expr, rootImport bool) error {
	f := moduleCall(p, expr)
	if f == nil {
		return nil
	}
	pos := p.Fset.Position(expr.Pos())
	switch f.Name() {
	case "ForRoot", "ForRootAsync":
		if !rootImport {
			return fmt.Errorf("%s: %s.%s must appear directly in the root module Imports", pos, f.Pkg().Name(), f.Name())
		}
	case "Register", "ForFeature":
		return fmt.Errorf("%s: %s is unsupported; use a static module for local providers or ForRoot in the root module Imports for application-wide initialization", pos, f.Name())
	}
	return nil
}

func (a *analyzer) dynamicModule(root *Module, call *ast.CallExpr, index int, chain string) (*Module, error) {
	p := root.Package
	at := p.Fset.Position(call.Pos())
	m := &Module{Package: p, Pos: at, dynamic: &registration{index: index}}
	// Compatibility adapter for the existing generic, variadic configuration
	// loader. It uses the same provider slots, exports and scope as other modules.
	if t := rootConfigType(p, call); t != nil {
		if prev := a.graph.config; prev != nil {
			return nil, fmt.Errorf("%s: duplicate appconfig.ForRoot registration, first at %s", at, prev.Pos)
		}
		named, ok := types.Unalias(t).(*types.Named)
		if _, isStruct := t.Underlying().(*types.Struct); !ok || !isStruct || named.Obj().Pkg() == nil {
			return nil, fmt.Errorf("%s: appconfig.ForRoot requires a named struct type, got %s", at, t)
		}
		m.ID = framework + "/appconfig.ForRoot"
		m.Global = true
		c := &Constructor{Module: m, Pos: at, Result: types.NewPointer(t), fromSlot: true}
		m.Providers = []*Constructor{c}
		m.Exports = []Export{{Type: c.Result, Pos: at}}
		a.graph.config = c
	} else {
		if err := modulePlacement(p, call, true); err != nil {
			return nil, err
		}
		f := moduleCall(p, call)
		if f == nil || (f.Name() != "ForRoot" && f.Name() != "ForRootAsync") {
			return nil, fmt.Errorf("%s: %s: %s", at, chain, direct)
		}
		m.ID = f.Pkg().Path() + "." + f.Name()
		m.dynamic.owner = f.Pkg().Path()
		for _, other := range a.graph.Modules {
			if other.dynamic != nil && other.dynamic.owner == m.dynamic.owner {
				return nil, fmt.Errorf("%s: duplicate root registration %s, first at %s", at, m.ID, other.Pos)
			}
		}
		if f.Pkg() != p.Types {
			m.Package = p.Imports[f.Pkg().Path()]
		}
		if m.Package == nil {
			return nil, fmt.Errorf("%s: missing module source for %s", at, m.ID)
		}
		if err := a.readFactory(m, f, p.TypesInfo.TypeOf(call.Fun).(*types.Signature)); err != nil {
			return nil, fmt.Errorf("%s: %s: %w", at, m.ID, err)
		}
	}
	a.graph.Modules = append(a.graph.Modules, m)
	return m, nil
}

// Only inspect a single returned literal. Neither the factory nor any user
// expression executes in the compiler. Direct parameters use the instantiated
// call signature so ForRootAsync[T](factory func(T)(Options,error)) works.
func (a *analyzer) readFactory(m *Module, f *types.Func, sig *types.Signature) error {
	p := m.Package
	var lit *ast.CompositeLit
	for _, file := range p.Syntax {
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || p.TypesInfo.Defs[fn.Name] != f || fn.Body == nil || len(fn.Body.List) != 1 {
				continue
			}
			if r, ok := fn.Body.List[0].(*ast.ReturnStmt); ok && len(r.Results) == 1 {
				lit, _ = ast.Unparen(r.Results[0]).(*ast.CompositeLit)
			}
		}
	}
	if lit == nil {
		return fmt.Errorf("expected a single return of a nestix.Module literal")
	}
	factory := func(item ast.Expr) (*Constructor, error) {
		pos := p.Fset.Position(item.Pos())
		typ := p.TypesInfo.TypeOf(item)
		for i := range f.Signature().Params().Len() {
			param := f.Signature().Params().At(i)
			if object(p, item) == param {
				typ = sig.Params().At(i).Type()
			}
		}
		if typ == nil {
			return nil, fmt.Errorf("%s: expected a typed provider", pos)
		}
		ctor, ok := typ.Underlying().(*types.Signature)
		if !ok {
			return nil, fmt.Errorf("%s: expected a typed factory or nestix.Value(options)", pos)
		}
		return (&Constructor{Module: m, Pos: pos}).signature(ctor, m.ID, true)
	}
	if err := a.readModule(m, lit, m.ID, false, factory); err != nil {
		return err
	}
	if len(m.Providers)+len(m.globalComponents) == 0 {
		return fmt.Errorf("expected at least one provider")
	}
	return nil
}
