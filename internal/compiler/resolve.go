package compiler

import (
	"fmt"
	"go/token"
	"go/types"
	"strings"
)

func (c *Constructor) label() string {
	return fmt.Sprintf("%s.%s (%s)", c.Module.ID, c.name(), c.Pos)
}

// Structural matching is local. Across module boundaries only the exact
// exported interface (or an alias) is visible, never its concrete implementer.
func (m *Module) local(t types.Type) []*Constructor {
	var matches []*Constructor
	for _, c := range m.Providers {
		if types.Identical(c.Result, t) || types.IsInterface(t) && types.AssignableTo(c.Result, t) {
			matches = append(matches, c)
		}
	}
	return matches
}

func (m *Module) visible(t types.Type) []*Constructor {
	matches := m.local(t)
	for _, child := range m.scope {
		for _, ex := range child.Exports {
			if types.Identical(ex.Type, t) {
				matches = append(matches, ex.Provider)
			}
		}
	}
	return matches
}

func (m *Module) unique(matches []*Constructor, at token.Position, chain string, t types.Type, exporting bool) (*Constructor, error) {
	switch len(matches) {
	case 0:
		hint := "register the requested type in this module's Providers"
		if exporting {
			hint = "register a local implementation in Providers before exporting this interface"
		} else if specific := m.visibilityHint(t); specific != "" {
			hint = specific
		} else if types.IsInterface(t) {
			hint = "register a local implementation in Providers or add the module that Exports this exact interface to Imports"
		} else {
			hint += "; for cross-module injection use an exported interface or export the exact public type"
		}
		return nil, fmt.Errorf("%s: %s -> %s: missing provider [generation]\n  hint: %s", at, chain, t, hint)
	case 1:
		return matches[0], nil
	}
	var labels []string
	for _, c := range matches {
		labels = append(labels, c.label())
	}
	return nil, fmt.Errorf("%s: %s -> %s: ambiguous providers [generation]: %s\n  hint: keep one matching provider or narrow the interface to select one implementation", at, chain, t, strings.Join(labels, ", "))
}

func (g *Graph) resolve() error {
	// Preserve the configuration conflict diagnostic and eager startup order.
	if cfg := g.config; cfg != nil {
		for _, m := range g.Modules {
			for _, c := range m.Providers {
				if c != cfg && types.Identical(c.Result, cfg.Result) {
					return fmt.Errorf("%s: provider %s conflicts with appconfig.ForRoot[%s] at %s", c.Pos, c.name(), cfg.Result.(*types.Pointer).Elem(), cfg.Pos)
				}
			}
		}
		// Eager validation even without consumers, before other providers.
		g.Order = append(g.Order, cfg)
	}
	for _, m := range g.Modules {
		if g.reused[m] {
			continue
		}
		for i := range m.Exports {
			ex := &m.Exports[i]
			provider, err := m.unique(m.local(ex.Type), ex.Pos, m.ID+" -> Export", ex.Type, true)
			if err != nil {
				return err
			}
			ex.Provider = provider
		}
	}
	// Mark actual providers, not interface types. A private implementation can
	// satisfy several interfaces, including one of its own dependencies.
	done := map[*Constructor]bool{}
	if g.config != nil {
		done[g.config] = true
	}
	active := map[*Constructor]bool{}
	var visit func(*Constructor, string) error
	visit = func(c *Constructor, chain string) error {
		if done[c] {
			return nil
		}
		if active[c] {
			return fmt.Errorf("%s: dependency cycle [generation]: %s\n  hint: remove a dependency in this chain or extract shared logic into a separate provider", c.Pos, chain)
		}
		active[c] = true
		for i, param := range c.Params {
			if g.reused[c.Module] {
				dep := c.Inputs[i]
				if err := visit(dep, chain+" -> "+dep.label()); err != nil {
					return err
				}
				continue
			}
			dep, edge, err := c.input(i, param, chain)
			if err != nil {
				return err
			}
			c.Inputs = append(c.Inputs, dep)
			if err := visit(dep, edge+" -> "+param.Type().String()+" -> "+dep.label()); err != nil {
				return err
			}
		}
		delete(active, c)
		done[c] = true
		g.Order = append(g.Order, c)
		return nil
	}
	for _, m := range g.Modules {
		for _, group := range [][]*Constructor{m.Providers, m.Controllers} {
			for _, c := range group {
				if err := visit(c, c.label()); err != nil {
					return err
				}
			}
		}
	}
	// Global bindings are independent of provider visibility and DI order.
	// Traverse imports once, even in a diamond.
	queue := []*Module{g.Root}
	seen := map[*Module]bool{}
	for len(queue) > 0 {
		m := queue[0]
		queue = queue[1:]
		if seen[m] {
			continue
		}
		seen[m] = true
		queue = append(queue, m.Imports...)
		for _, c := range m.globalComponents {
			if err := c.bindInputs(c.globalMarker + " -> " + c.label()); err != nil {
				return err
			}
			g.Order = append(g.Order, c)
		}
	}
	return nil
}

func (c *Constructor) input(i int, param *types.Var, chain string) (*Constructor, string, error) {
	at := c.Module.Package.Fset.Position(param.Pos())
	if !at.IsValid() {
		at = c.Pos
	}
	edge := chain
	if c.Func == nil && !c.fromSlot {
		edge += fmt.Sprintf(" -> %s.%s (%s)", c.name(), param.Name(), at)
	} else {
		edge += fmt.Sprintf(" -> argument[%d]", i+c.paramOffset)
	}
	matches := c.Module.visible(param.Type())
	dep, err := c.Module.unique(matches, at, edge, param.Type(), false)
	if err != nil {
		return nil, edge, err
	}
	return dep, edge, nil
}

// Request components consume ordinary providers without becoming providers
// themselves. Bind them after the provider graph has been checked for cycles.
func (c *Constructor) bindInputs(chain string) error {
	for i, param := range c.Params {
		dep, _, err := c.input(i, param, chain)
		if err != nil {
			return err
		}
		c.Inputs = append(c.Inputs, dep)
	}
	return nil
}

func namedType(t types.Type, path, name string) bool {
	n, ok := types.Unalias(t).(*types.Named)
	return ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == path && n.Obj().Name() == name
}

func guardSignature(s *types.Signature) bool {
	p, r := s.Params(), s.Results()
	return p.Len() == 2 && r.Len() == 2 && !s.Variadic() &&
		namedType(p.At(0).Type(), "context", "Context") &&
		namedType(p.At(1).Type(), "net/http", "Header") &&
		types.Identical(r.At(0).Type(), p.At(0).Type()) &&
		types.Identical(r.At(1).Type(), types.Universe.Lookup("error").Type())
}
