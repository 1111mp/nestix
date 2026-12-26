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
	for _, child := range m.Imports {
		for _, ex := range child.Exports {
			if types.Identical(ex.Type, t) {
				matches = append(matches, ex.Provider)
			}
		}
	}
	return matches
}

func unique(matches []*Constructor, at token.Position, chain string, t types.Type, exporting bool) (*Constructor, error) {
	switch len(matches) {
	case 0:
		hint := "register the requested type in this module's Providers"
		if exporting {
			hint = "register a local implementation in Providers before exporting this interface"
		} else if types.IsInterface(t) {
			hint = "register a local implementation in Providers or add the module that Exports this exact interface to Imports"
		} else {
			hint += "; for cross-module injection use an exported interface"
		}
		return nil, fmt.Errorf("%s: %s -> %s: missing provider\n  hint: %s", at, chain, t, hint)
	case 1:
		return matches[0], nil
	}
	var labels []string
	for _, c := range matches {
		labels = append(labels, c.label())
	}
	return nil, fmt.Errorf("%s: %s -> %s: ambiguous providers: %s\n  hint: keep one matching provider or narrow the interface to select one implementation", at, chain, t, strings.Join(labels, ", "))
}

func (g *Graph) resolve() error {
	for _, m := range g.Modules {
		if g.reused[m] {
			continue
		}
		for i := range m.Exports {
			ex := &m.Exports[i]
			provider, err := unique(m.local(ex.Type), ex.Pos, m.ID+" -> Export", ex.Type, true)
			if err != nil {
				return err
			}
			ex.Provider = provider
		}
	}
	// Mark actual providers, not interface types. A private implementation can
	// satisfy several interfaces, including one of its own dependencies.
	done := map[*Constructor]bool{}
	active := map[*Constructor]bool{}
	var visit func(*Constructor, string) error
	visit = func(c *Constructor, chain string) error {
		if done[c] {
			return nil
		}
		if active[c] {
			return fmt.Errorf("%s: dependency cycle: %s\n  hint: remove a dependency in this chain or extract shared logic into a separate provider", c.Pos, chain)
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
			at := c.Module.Package.Fset.Position(param.Pos())
			if !at.IsValid() {
				at = c.Pos
			}
			edge := chain
			if c.Func == nil {
				edge += fmt.Sprintf(" -> %s.%s (%s)", c.name(), param.Name(), at)
			}
			dep, err := unique(c.Module.visible(param.Type()), at, edge, param.Type(), false)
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
	return nil
}
