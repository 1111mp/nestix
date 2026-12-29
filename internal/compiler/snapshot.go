package compiler

import (
	"context"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/1111mp/nestix/route"
	"golang.org/x/mod/modfile"
	"golang.org/x/tools/go/packages"
)

// Bump when generated code changes independently of the application sources.
const assemblyVersion = 4

// Snapshot is transferred between disposable workers. It contains no syntax,
// token.Pos or go/types objects. Cache paths refer to Go's immutable build IDs.
type Snapshot struct {
	AssemblyVersion int
	Display         Display
	Modules         map[string]bindings
	Digest          string
	Entry, Version  string
	Sources         map[string]sourcePackage
	Archives        map[string]string
	Routes          map[string][]routeSummary
}

func (s *Snapshot) cachedFiles(dir string, modular bool) assembly {
	if s.AssemblyVersion != assemblyVersion {
		return nil
	}
	return readCache(dir, s.Digest, modular)
}

type sourcePackage struct {
	Files, Imports []string
	Name           string
}

type routeSummary struct {
	Response                             route.Response
	Class, Metadata                      []metadataRef
	Guards, Filters, Interceptors, Pipes []componentRef
	Path, Method, Verb                   string
	Pos                                  token.Position
}

func (s *Snapshot) capture(dir string, g *Graph) {
	data, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		return
	}
	m, err := modfile.Parse("go.mod", data, nil)
	if err != nil || m.Go == nil || m.Module == nil {
		return
	}
	s.Version = "go" + m.Go.Version
	s.Sources = map[string]sourcePackage{}
	s.Archives = map[string]string{}
	local := func(path string) bool {
		return path == m.Module.Mod.Path || strings.HasPrefix(path, m.Module.Mod.Path+"/")
	}
	valid := true
	packages.Visit([]*packages.Package{g.entry}, func(p *packages.Package) bool {
		if !local(p.PkgPath) {
			if p.ExportFile == "" && p.PkgPath != "unsafe" {
				valid = false
			}
			s.Archives[p.PkgPath] = p.ExportFile
			return false
		}
		if len(p.GoFiles) == 0 || !slices.Equal(p.GoFiles, p.CompiledGoFiles) {
			valid = false
			return false
		}
		for _, path := range p.GoFiles {
			rel, e := filepath.Rel(dir, path)
			if e != nil || !filepath.IsLocal(rel) {
				valid = false
				return false
			}
			data, e := os.ReadFile(path)
			if e != nil || directives(string(data)) {
				valid = false
				return false
			}
		}
		s.Sources[p.PkgPath] = sourcePackage{p.GoFiles, slices.Sorted(maps.Keys(p.Imports)), p.Name}
		return true
	}, nil)
	// External consumers may contain writes or custom validation hints.
	visitConsumers(g.entry, func(p *packages.Package) { valid = valid && local(p.PkgPath) })
	if !valid {
		*s = Snapshot{}
		return
	}
	s.Entry = g.entry.PkgPath
	s.Routes = map[string][]routeSummary{}
	g.saveBindings(s)
	g.snapshot = s
}

func directives(src string) bool {
	return strings.Contains(src, "//go:") || strings.Contains(src, "+build") || strings.Contains(src, "//line ") || strings.Contains(src, "/*line ")
}

type packageImports map[string]*packages.Package

func (im packageImports) Import(path string) (*types.Package, error) {
	if p := im[path]; p != nil {
		return p.Types, nil
	}
	return nil, os.ErrNotExist
}

// The import set and build constraints must stay fixed. The monitor rejects
// creates/deletes and build metadata changes before sending the snapshot.
func (s *Snapshot) affected(edits []string) map[string]bool {
	reverse := map[string][]string{}
	owners := map[string]string{}
	for path, p := range s.Sources {
		for _, file := range p.Files {
			owners[file] = path
		}
		for _, dep := range p.Imports {
			reverse[dep] = append(reverse[dep], path)
		}
	}
	dirty := map[string]bool{}
	var mark func(string)
	mark = func(path string) {
		if dirty[path] {
			return
		}
		dirty[path] = true
		for _, parent := range reverse[path] {
			mark(parent)
		}
	}
	for _, file := range edits {
		if owners[file] == "" {
			return nil
		}
		mark(owners[file])
	}
	return dirty
}

// Rebind application declarations against a single fresh compiler importer.
// Reusing type objects, including named interfaces, across workers is unsafe.
func (s *Snapshot) reload(ctx context.Context, dirty map[string]bool) (*Graph, error) {
	fs := token.NewFileSet()
	external := importer.ForCompiler(fs, "gc", func(path string) (io.ReadCloser, error) { return os.Open(s.Archives[path]) })
	built := packageImports{}
	var checkErr error
	var load func(string) *packages.Package
	load = func(path string) *packages.Package {
		if ctx.Err() != nil {
			return nil
		}
		if p := built[path]; p != nil {
			return p
		}
		p := &packages.Package{ID: path, PkgPath: path, Fset: fs, Imports: packageImports{}}
		meta, local := s.Sources[path]
		if !local {
			typ, err := external.Import(path)
			if err != nil {
				return nil
			}
			p.Types = typ
			built[path] = p
			return p
		}
		p.Name = meta.Name
		for _, dep := range meta.Imports {
			q := load(dep)
			if q == nil {
				return nil
			}
			p.Imports[dep] = q
		}
		seen := map[string]bool{}
		for _, name := range meta.Files {
			data, err := os.ReadFile(name)
			if err != nil || directives(string(data)) {
				return nil
			}
			f, err := parser.ParseFile(fs, name, data, parser.ParseComments|parser.SkipObjectResolution)
			if err != nil || f.Name.Name != p.Name {
				return nil
			}
			for _, spec := range f.Imports {
				key, err := strconv.Unquote(spec.Path.Value)
				if err != nil || p.Imports[key] == nil {
					return nil
				}
				seen[key] = true
			}
			p.Syntax = append(p.Syntax, f)
		}
		if len(seen) != len(p.Imports) {
			return nil
		}
		p.TypesInfo = &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}, Selections: map[*ast.SelectorExpr]*types.Selection{}, Instances: map[*ast.Ident]types.Instance{}}
		cfg := types.Config{Importer: packageImports(p.Imports), Sizes: types.SizesFor("gc", runtime.GOARCH), GoVersion: s.Version}
		// Clean packages only need their declarations rebound. Keep bodies
		// that can affect writes or validation hints, even in unchanged packages.
		if !dirty[path] && passiveBodies(p.Syntax) {
			cfg.IgnoreFuncBodies = true
			cfg.DisableUnusedImportCheck = true
		}
		typ, err := cfg.Check(path, fs, p.Syntax, p.TypesInfo)
		if err != nil {
			checkErr = err
			return nil
		}
		p.Types = typ
		built[path] = p
		return p
	}
	entry := load(s.Entry)
	if entry == nil {
		return nil, checkErr
	}
	g, err := analyzeRevision(entry, s, dirty)
	if err != nil {
		return nil, err
	}
	g.saveBindings(s)
	g.snapshot = s
	g.dirty = dirty
	g.priorRoutes = s.Routes
	s.Routes = map[string][]routeSummary{}
	return g, nil
}

func (g *Graph) controllerRoutes(p *packages.Package, t *types.Named, ptr bool) ([]endpoint, error) {
	if g.snapshot == nil {
		return discover(p, t, ptr)
	}
	key := p.PkgPath + "." + t.Obj().Name() + strconv.FormatBool(ptr)
	if !g.dirty[p.PkgPath] && len(g.priorRoutes[key]) > 0 {
		var result []endpoint
		for _, r := range g.priorRoutes[key] {
			obj, _, _ := types.LookupFieldOrMethod(t, ptr, p.Types, r.Method)
			fn, ok := obj.(*types.Func)
			if !ok || !signature(fn) {
				return discover(p, t, ptr)
			}
			dto := fn.Signature().Params().At(1).Type().Underlying().(*types.Struct)
			result = append(result, endpoint{r.Response, r.Path, r.Method, r.Verb, r.Pos, dto, r.Guards, r.Filters, r.Interceptors, r.Pipes, r.Class, r.Metadata})
		}
		g.snapshot.Routes[key] = g.priorRoutes[key]
		return result, nil
	}
	rs, err := discover(p, t, ptr)
	if err == nil {
		var summary []routeSummary
		for _, r := range rs {
			summary = append(summary, routeSummary{r.response, r.class, r.metadata, r.guards, r.filters, r.interceptors, r.pipes, r.path, r.method, r.verb, r.pos})
		}
		g.snapshot.Routes[key] = summary
	}
	return rs, err
}

func passiveBodies(files []*ast.File) bool {
	for _, f := range files {
		for node := range ast.Preorder(f) {
			switch n := node.(type) {
			case *ast.FuncDecl:
				// Module factories contain declarations needed even on a clean reload.
				if n.Recv == nil && (n.Name.Name == "ForRoot" || n.Name.Name == "ForRootAsync") {
					return false
				}
				if n.Body != nil && !ordinary(n.Body) {
					return false
				}
			case *ast.FuncLit:
				return false
			}
		}
	}
	return true
}
