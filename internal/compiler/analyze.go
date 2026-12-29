// Package compiler analyzes application declarations without executing user code.
package compiler

import (
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/packages"
)

const framework = "github.com/1111mp/nestix"
const direct = "use a direct reference such as nestix.New(AppModule) or Imports: []nestix.Module{users.Module} to a package-level nestix.Module literal"

// Graph retains source and type information for generation. Both lists are in
// dependency-first order, with ties broken by source declaration order.
type Graph struct {
	reused      map[*Module]bool
	snapshot    *Snapshot
	priorRoutes map[string][]routeSummary
	dirty       map[string]bool
	entry       *packages.Package
	warn        func(string)
	hints       sourceHints
	config      *Constructor

	Root    *Module
	Modules []*Module
	Order   []*Constructor
}

type Module struct {
	ID                     string
	Global                 bool
	known                  []*Module // diagnostic candidates only
	scope                  []*Module // direct imports plus reachable global modules
	dynamic                *registration
	Package                *packages.Package
	Pos                    token.Position
	Imports                []*Module
	Providers, Controllers []*Constructor
	globalComponents       []*Constructor
	Exports                []Export
}

type Export struct {
	Type     types.Type
	Pos      token.Position
	Provider *Constructor
}

type Constructor struct {
	Module *Module
	Func   *types.Func
	Pos    token.Position
	Result types.Type
	// Params holds function parameters or, when Func is nil, tagged fields.
	Params      []*types.Var
	paramOffset int // application-supplied parameters omitted from Params
	// Inputs maps each parameter to its resolved provider.
	Inputs             []*Constructor
	globalMarker       string
	request, transient bool
	// A dynamic factory uses its original slot even when mixed with markers.
	slot     int
	fromSlot bool
}

// Analyze loads the active build of the entry package, including dependencies
// outside the application's module. Tests and unrelated packages are excluded.
func Analyze(dir string) (*Graph, error) {
	return loadGraph(context.Background(), dir)
}

func loadGraph(ctx context.Context, dir string) (*Graph, error) {
	return loadSnapshot(ctx, dir, nil)
}

func loadSnapshot(ctx context.Context, dir string, s *Snapshot) (*Graph, error) {
	// Discover consumers without parsing the framework and its dependencies.
	// Match the staged build flags so go list -export can reuse its cache.
	cfg := &packages.Config{
		Context: ctx, Dir: dir,
		Mode:       packages.NeedName | packages.NeedImports | packages.NeedDeps,
		BuildFlags: []string{"-mod=readonly", "-trimpath"},
	}
	meta, err := packages.Load(cfg, ".")
	if err != nil {
		return nil, err
	}
	if len(meta) != 1 {
		return nil, fmt.Errorf("expected one entry package, got %d", len(meta))
	}
	entry := meta[0].PkgPath
	paths := []string{"."}
	visitConsumers(meta[0], func(p *packages.Package) {
		if p != meta[0] {
			paths = append(paths, p.PkgPath)
		}
	})
	// Load all declarations in the same type universe. Never combine objects
	// from separate packages.Load calls.
	cfg.Mode = packages.LoadSyntax
	if s != nil {
		cfg.Mode |= packages.NeedExportFile
	}
	roots, err := packages.Load(cfg, paths...)
	if err != nil {
		return nil, err
	}
	for _, p := range roots {
		if p.PkgPath == entry && !p.IllTyped {
			g, err := analyze(p)
			if err == nil && g.hasControllerSources(roots) {
				if s != nil {
					s.capture(dir, g)
				}
				return g, nil
			}
			break
		}
	}
	// Export data omits comments and precise parameter positions.
	// Keep full analysis for split controller packages and diagnostics.
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return diagnosticsGraph(ctx, dir)
}

func diagnosticsGraph(ctx context.Context, dir string) (*Graph, error) {
	roots, err := packages.Load(&packages.Config{Context: ctx, Dir: dir, Mode: packages.LoadAllSyntax, BuildFlags: []string{"-mod=readonly", "-trimpath"}}, ".")
	if err != nil {
		return nil, err
	}
	if len(roots) != 1 {
		return nil, fmt.Errorf("expected one entry package, got %d", len(roots))
	}
	return analyze(roots[0])
}

func (g *Graph) hasControllerSources(roots []*packages.Package) bool {
	sources := make(map[*types.Package]bool)
	for _, p := range roots {
		sources[p.Types] = true
	}
	for _, m := range g.Modules {
		for _, c := range m.Controllers {
			if t, _ := receiver(c.Result); t != nil && !sources[t.Obj().Pkg()] {
				return false
			}
		}
	}
	return true
}

type declaration struct {
	pkg  *packages.Package
	expr ast.Expr
	doc  *ast.CommentGroup
}

type analyzer struct {
	graph   Graph
	decls   map[*types.Var]declaration
	modules map[*types.Var]*Module
	writes  map[*types.Var]token.Position
}

func visitConsumers(entry *packages.Package, visit func(*packages.Package)) {
	// A package may write an imported declaration without importing nestix
	// directly. Index the reverse dependency closure, skipping the framework itself.
	consumers := map[string]bool{framework: true, framework + "/route": true}
	packages.Visit([]*packages.Package{entry}, func(p *packages.Package) bool {
		return p.PkgPath != framework
	}, func(p *packages.Package) {
		if p.PkgPath == framework {
			return
		}
		for path := range p.Imports {
			if consumers[path] {
				consumers[p.PkgPath] = true
				visit(p)
				break
			}
		}
	})
}

func analyze(entry *packages.Package) (*Graph, error) {
	return analyzeRevision(entry, nil, nil)
}

func analyzeRevision(entry *packages.Package, s *Snapshot, dirty map[string]bool) (*Graph, error) {
	a := &analyzer{decls: make(map[*types.Var]declaration), modules: make(map[*types.Var]*Module), writes: make(map[*types.Var]token.Position)}
	a.graph.entry = entry
	var diagnostics []error
	var initCycle bool
	packages.Visit([]*packages.Package{entry}, func(p *packages.Package) bool {
		for _, e := range p.Errors {
			diagnostics = append(diagnostics, e)
			initCycle = initCycle || strings.HasPrefix(e.Msg, "initialization cycle")
		}
		return true
	}, nil)
	// Preserve the Go checker's original initialization-cycle chain.
	if len(diagnostics) > 0 {
		err := errors.Join(diagnostics...)
		if initCycle {
			err = fmt.Errorf("%w\n  hint: break the initialization chain; for circular module Imports, move shared providers into a third module", err)
		}
		return nil, err
	}
	visitConsumers(entry, a.index)
	var root *ast.CallExpr
	for _, file := range entry.Syntax {
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || fn.Name.Name != "main" || fn.Body == nil {
				continue
			}
			for call := range ast.Preorder(fn.Body) {
				c, ok := call.(*ast.CallExpr)
				if !ok || !frameworkFunc(entry, c.Fun, "New") {
					continue
				}
				if root != nil {
					return nil, fmt.Errorf("%s: multiple nestix.New calls, first at %s", entry.Fset.Position(c.Pos()), entry.Fset.Position(root.Pos()))
				}
				root = c
			}
		}
	}
	if root == nil {
		return nil, fmt.Errorf("%s: missing nestix.New in main, %s", entry.PkgPath, direct)
	}
	var err error
	a.graph.Root, err = a.module(entry, root.Args[0], "main -> nestix.New", true)
	if err != nil {
		return nil, err
	}
	if err := a.graph.visibility(); err != nil {
		return nil, err
	}
	if s != nil {
		a.graph.restoreBindings(s, dirty)
	}
	if err = a.graph.resolve(); err != nil {
		return nil, err
	}
	return &a.graph, nil
}

// Only accept a name or a package-qualified name, never a field or method.
func object(p *packages.Package, e ast.Expr) types.Object {
	switch x := ast.Unparen(e).(type) {
	case *ast.Ident:
		return p.TypesInfo.ObjectOf(x)
	case *ast.SelectorExpr:
		if p.TypesInfo.Selections[x] == nil {
			return p.TypesInfo.ObjectOf(x.Sel)
		}
	}
	return nil
}

func frameworkFunc(p *packages.Package, e ast.Expr, name string) bool {
	f, ok := object(p, e).(*types.Func)
	return ok && f.Pkg() != nil && f.Pkg().Path() == framework && f.Name() == name
}

func (a *analyzer) index(p *packages.Package) {
	for _, file := range p.Syntax {
		for _, decl := range file.Decls {
			d, ok := decl.(*ast.GenDecl)
			if !ok || d.Tok != token.VAR {
				continue
			}
			for _, spec := range d.Specs {
				s := spec.(*ast.ValueSpec)
				if len(s.Values) != len(s.Names) {
					continue
				}
				for i, id := range s.Names {
					if v, ok := p.TypesInfo.Defs[id].(*types.Var); ok {
						doc := s.Doc
						if !d.Lparen.IsValid() {
							doc = d.Doc
						}
						a.decls[v] = declaration{p, s.Values[i], doc}
					}
				}
			}
		}
		for node := range ast.Preorder(file) {
			switch n := node.(type) {
			case *ast.AssignStmt:
				for _, lhs := range n.Lhs {
					a.write(p, lhs)
				}
			case *ast.UnaryExpr:
				if n.Op == token.AND {
					a.write(p, n.X)
				}
			case *ast.CallExpr:
				a.graph.hints.record(p, n)
				if b, ok := object(p, n.Fun).(*types.Builtin); ok && (b.Name() == "copy" || b.Name() == "clear") {
					a.write(p, n.Args[0])
				}
			case *ast.RangeStmt:
				if n.Tok == token.ASSIGN {
					a.write(p, n.Key)
					a.write(p, n.Value)
				}
			}
		}
	}
}

// Track direct assignments, field/index writes and address escapes. Arbitrary
// side effects through aliases cannot be proved safe by a syntax scan.
func (a *analyzer) write(p *packages.Package, e ast.Expr) {
	if e == nil {
		return
	}
	pos := p.Fset.Position(e.Pos())
	for {
		if v, ok := object(p, e).(*types.Var); ok {
			if _, exists := a.writes[v]; !exists {
				a.writes[v] = pos
			}
			return
		}
		switch x := ast.Unparen(e).(type) {
		case *ast.SelectorExpr:
			e = x.X
		case *ast.IndexExpr:
			e = x.X
		case *ast.SliceExpr:
			e = x.X
		default:
			return
		}
	}
}

func (a *analyzer) module(p *packages.Package, e ast.Expr, chain string, root bool) (*Module, error) {
	pos := p.Fset.Position(e.Pos())
	if err := modulePlacement(p, e, false); err != nil {
		return nil, err
	}
	v, _ := object(p, e).(*types.Var)
	d, ok := a.decls[v]
	if !ok {
		return nil, fmt.Errorf("%s: %s: %s", pos, chain, direct)
	}
	id := v.Pkg().Path() + "." + v.Name()
	chain += " -> " + id
	if m := a.modules[v]; m != nil {
		return m, nil
	}
	p = d.pkg
	if err := modulePlacement(p, d.expr, false); err != nil {
		return nil, err
	}
	lit, ok := ast.Unparen(d.expr).(*ast.CompositeLit)
	if !ok {
		return nil, fmt.Errorf("%s: %s: %s", p.Fset.Position(d.expr.Pos()), chain, direct)
	}
	if at, modified := a.writes[v]; modified {
		return nil, fmt.Errorf("%s: %s: dynamic module modification, %s", at, chain, direct)
	}
	m := &Module{ID: id, Package: p, Pos: p.Fset.Position(v.Pos())}
	if err := a.readModule(m, lit, chain, root, nil); err != nil {
		return nil, err
	}
	if err := m.discoverTypes(v, d.doc); err != nil {
		return nil, err
	}
	a.modules[v] = m
	a.graph.Modules = append(a.graph.Modules, m)
	return m, nil
}

func exportType(p *packages.Package, e ast.Expr) types.Type {
	if call, ok := ast.Unparen(e).(*ast.CallExpr); ok {
		if x, ok := ast.Unparen(call.Fun).(*ast.IndexExpr); ok && frameworkFunc(p, x.X, "Export") {
			return p.TypesInfo.TypeOf(x.Index)
		}
	}
	return nil
}

// Resolve the actual generic function, including aliased imports.
func rootConfigType(p *packages.Package, e ast.Expr) types.Type {
	call, ok := ast.Unparen(e).(*ast.CallExpr)
	if !ok {
		return nil
	}
	x, ok := ast.Unparen(call.Fun).(*ast.IndexExpr)
	if !ok {
		return nil
	}
	f, ok := object(p, x.X).(*types.Func)
	if !ok || f.Pkg() == nil || f.Pkg().Path() != framework+"/appconfig" || f.Name() != "ForRoot" {
		return nil
	}
	return p.TypesInfo.TypeOf(x.Index)
}

// Static and dynamic modules share the same visibility and registration rules.
func (a *analyzer) readModule(m *Module, lit *ast.CompositeLit, chain string, root bool, factory func(ast.Expr) (*Constructor, error)) error {
	p := m.Package
	for _, field := range lit.Elts {
		kv, ok := field.(*ast.KeyValueExpr)
		if !ok {
			return fmt.Errorf("%s: %s: use named module fields", p.Fset.Position(field.Pos()), chain)
		}
		name := kv.Key.(*ast.Ident).Name
		if name == "Global" {
			global, err := globalFlag(p, kv.Value)
			if err != nil {
				return err
			}
			m.Global = global
			continue
		}
		list, ok := ast.Unparen(kv.Value).(*ast.CompositeLit)
		if !ok {
			return fmt.Errorf("%s: %s: expected a slice literal, %s", p.Fset.Position(kv.Pos()), chain, direct)
		}
		if factory != nil && name != "Providers" && name != "Exports" {
			return fmt.Errorf("%s: unsupported dynamic field %s", m.Pos, name)
		}
		for index, item := range list.Elts {
			at := p.Fset.Position(item.Pos())
			if name != "Imports" && rootConfigType(p, item) != nil {
				return fmt.Errorf("%s: appconfig.ForRoot must appear directly in the root module Imports", at)
			}
			switch name {
			case "Imports":
				var child *Module
				var err error
				if call, ok := ast.Unparen(item).(*ast.CallExpr); ok && root {
					child, err = a.dynamicModule(m, call, index, chain)
				} else {
					child, err = a.module(p, item, chain, false)
				}
				if err != nil {
					return err
				}
				if !slices.Contains(m.Imports, child) {
					m.Imports = append(m.Imports, child)
				}
			case "Exports":
				t := exportType(p, item)
				if !exportable(t) {
					return fmt.Errorf("%s: %s: expected nestix.Export[Interface]() or nestix.Export[*PublicType]()", at, chain)
				}
				for _, prev := range m.Exports {
					if types.Identical(prev.Type, t) {
						return fmt.Errorf("%s: %s: duplicate export %s at %s\n  hint: keep one entry for this type in Exports", at, chain, t, prev.Pos)
					}
				}
				m.Exports = append(m.Exports, Export{Type: t, Pos: at})
			case "Providers", "Controllers":
				var c *Constructor
				var err error
				call, isCall := ast.Unparen(item).(*ast.CallExpr)
				markerName := ""
				if name == "Providers" && isCall {
					switch {
					case frameworkFunc(p, call.Fun, "GlobalGuard"):
						markerName = "GlobalGuard"
					case frameworkFunc(p, call.Fun, "GlobalInterceptor"):
						markerName = "GlobalInterceptor"
					case frameworkFunc(p, call.Fun, "GlobalPipe"):
						markerName = "GlobalPipe"
					case frameworkFunc(p, call.Fun, "GlobalFilter"):
						markerName = "GlobalFilter"
					}
				}
				global := markerName != ""
				if global {
					item = call.Args[0]
				}
				var request, transient bool
				if wrapper, ok := ast.Unparen(item).(*ast.CallExpr); ok {
					request = frameworkFunc(p, wrapper.Fun, "RequestScoped")
					transient = frameworkFunc(p, wrapper.Fun, "Transient")
					if transient && (name != "Providers" || global) {
						return fmt.Errorf("%s: Transient requires an injectable provider", at)
					}
					if request || transient {
						item = wrapper.Args[0]
					}
				}
				_, marker := ast.Unparen(item).(*ast.CompositeLit)
				if factory != nil && !(global && marker) {
					c, err = factory(item)
					if err == nil {
						c.fromSlot = true
						c.slot = index
					}
				} else {
					c, err = m.constructor(item, name == "Providers")
				}
				if err != nil {
					return fmt.Errorf("%s: %s -> %s: %w", at, chain, name, err)
				}
				c.request, c.transient = request, transient
				if request && c.paramOffset == 0 && (c.Func != nil || c.fromSlot) && len(c.Params) > 0 && namedType(c.Params[0].Type(), "context", "Context") {
					c.Params = c.Params[1:]
					c.paramOffset = 1
				}
				if global {
					if markerName == "GlobalInterceptor" && !implementsInterceptor(c.Result) {
						return fmt.Errorf("%s: %s -> GlobalInterceptor: %s does not implement route.HTTPInterceptor", at, chain, c.Result)
					}
					if markerName == "GlobalPipe" && !implementsPipe(c.Result) {
						return fmt.Errorf("%s: %s -> GlobalPipe: %s does not implement route.PipeTransform", at, chain, c.Result)
					}
					if markerName == "GlobalFilter" && !implementsFilter(c.Result) {
						return fmt.Errorf("%s: %s -> GlobalFilter: %s does not implement route.ExceptionFilter", at, chain, c.Result)
					}
					if markerName == "GlobalGuard" && !implementsGuard(c.Result) {
						return fmt.Errorf("%s: %s -> GlobalGuard: %s does not implement route.Guard", at, chain, c.Result)
					}
					c.globalMarker = markerName
					m.globalComponents = append(m.globalComponents, c)
					continue
				}
				if err := m.register(c, name, chain, false); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
