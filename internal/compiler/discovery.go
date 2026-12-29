package compiler

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"strings"
)

// Explicit registrations are collected first. A controller annotation also
// supplies route metadata for handwritten constructors returning T or *T.
func (m *Module) register(c *Constructor, role, chain string, discovered bool) error {
	for _, group := range [][]*Constructor{m.Providers, m.Controllers} {
		for _, prev := range group {
			same := types.Identical(prev.Result, c.Result)
			if discovered {
				t, _ := receiver(prev.Result)
				u, _ := receiver(c.Result)
				same = same || t != nil && t == u
			}
			if same {
				hint := "keep a single registration across Providers and Controllers"
				if discovered {
					hint = "remove the explicit registration or disable @Discover and register components explicitly"
				}
				return fmt.Errorf("%s: %s -> %s: duplicate registration of %s by %s [generation], already registered by %s\n  hint: %s", c.Pos, chain, role, c.Result, m.ID+"."+c.name(), prev.label(), hint)
			}
		}
	}
	if role == "Controllers" {
		m.Controllers = append(m.Controllers, c)
	} else {
		m.Providers = append(m.Providers, c)
	}
	return nil
}

func (m *Module) discoverTypes(module *types.Var, doc *ast.CommentGroup) error {
	p := m.Package
	var enabled token.Position
	for line, at := range annotations(p, doc) {
		if strings.Fields(line)[0] != "@Discover" {
			continue
		}
		if line != "@Discover" {
			return fmt.Errorf("%s: expected standalone @Discover", at)
		}
		if enabled.IsValid() {
			return fmt.Errorf("%s: duplicate @Discover, first at %s\n  hint: keep one @Discover annotation on this module", at, enabled)
		}
		enabled = at
	}
	if !enabled.IsValid() {
		return nil
	}
	// Include even unreferenced module variables in this package. They would
	// otherwise make ownership depend on which application loads the package.
	scope := p.Types.Scope()
	for _, name := range scope.Names() {
		if v, ok := scope.Lookup(name).(*types.Var); ok && v != module && types.Identical(v.Type(), module.Type()) {
			return fmt.Errorf("%s: %s: @Discover with multiple modules (also %s at %s), use explicit Providers and Controllers", enabled, m.ID, name, p.Fset.Position(v.Pos()))
		}
	}
	// packages.Load supplies active files in compiled file order. Walk the
	// declarations in source order, independently of type-checker map order.
	for _, file := range p.Syntax {
		for _, decl := range file.Decls {
			d, ok := decl.(*ast.GenDecl)
			if !ok || d.Tok != token.TYPE {
				continue
			}
			for _, spec := range d.Specs {
				ts := spec.(*ast.TypeSpec)
				doc := ts.Doc
				if !d.Lparen.IsValid() {
					doc = d.Doc
				}
				obj, _ := p.TypesInfo.Defs[ts.Name].(*types.TypeName)
				var role string
				var pos token.Position
				for line, at := range annotations(p, doc) {
					var next string
					switch strings.Fields(line)[0] {
					case "@Provider":
						if line != "@Provider" {
							return fmt.Errorf("%s: expected standalone @Provider", at)
						}
						next = "Providers"
					case "@Controller":
						next = "Controllers"
					default:
						continue
					}
					if role != "" {
						return fmt.Errorf("%s: %s.%s: duplicate registration via %s, first via %s at %s\n  hint: keep only one @Provider or @Controller annotation on this type", at, m.ID, ts.Name.Name, next, role, pos)
					}
					role, pos = next, at
				}
				if role == "" {
					continue
				}
				if role == "Controllers" && m.hasController(obj) {
					continue
				}
				c, err := (&Constructor{Module: m, Pos: pos}).automatic(obj)
				if err != nil {
					return fmt.Errorf("%s: %s -> %s: %w", pos, m.ID, ts.Name.Name, err)
				}
				if err := m.register(c, role, m.ID, true); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (m *Module) hasController(obj *types.TypeName) bool {
	for _, c := range m.Controllers {
		if t, _ := receiver(c.Result); t != nil && t.Obj() == obj {
			return true
		}
	}
	return false
}
