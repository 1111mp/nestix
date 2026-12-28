package compiler

import "slices"

// Provider ordinals are local to one unchanged module. Global constructor
// ordinals may change whenever another module is inserted or removed.
type providerRef struct {
	Module string
	Index  int
}

type bindings struct {
	Imports []string
	Exports []providerRef
	Inputs  [][]providerRef
}

func importsOf(m *Module) []string {
	var ids []string
	for _, child := range m.scope {
		ids = append(ids, child.ID)
	}
	return ids
}

func (g *Graph) saveBindings(s *Snapshot) {
	refs := map[*Constructor]providerRef{}
	for _, m := range g.Modules {
		for i, c := range m.Providers {
			refs[c] = providerRef{m.ID, i}
		}
	}
	s.Modules = map[string]bindings{}
	for _, m := range g.Modules {
		b := bindings{Imports: importsOf(m)}
		for _, ex := range m.Exports {
			b.Exports = append(b.Exports, refs[ex.Provider])
		}
		for _, group := range [][]*Constructor{m.Providers, m.Controllers} {
			for _, c := range group {
				var inputs []providerRef
				for _, dep := range c.Inputs {
					inputs = append(inputs, refs[dep])
				}
				b.Inputs = append(b.Inputs, inputs)
			}
		}
		s.Modules[m.ID] = b
	}
}

// Rebuild reachability first, including all registrations (also candidates
// that did not match before). Invalidate along both removed and added edges.
func (g *Graph) restoreBindings(s *Snapshot, dirty map[string]bool) {
	reverse := map[string][]string{}
	byID := map[string]*Module{}
	var queue []string
	for id, old := range s.Modules {
		for _, child := range old.Imports {
			reverse[child] = append(reverse[child], id)
		}
	}
	for _, m := range g.Modules {
		byID[m.ID] = m
		ids := importsOf(m)
		for _, child := range ids {
			reverse[child] = append(reverse[child], m.ID)
		}
		old, ok := s.Modules[m.ID]
		if !ok || m.dynamic != nil && dirty[g.Root.Package.PkgPath] || dirty[m.Package.PkgPath] || !slices.Equal(ids, old.Imports) {
			queue = append(queue, m.ID)
		}
	}
	for id := range s.Modules {
		if byID[id] == nil {
			queue = append(queue, id)
		}
	}
	changed := map[string]bool{}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		if changed[id] {
			continue
		}
		changed[id] = true
		queue = append(queue, reverse[id]...)
	}
	g.reused = map[*Module]bool{}
	lookup := func(ref providerRef) *Constructor {
		m := byID[ref.Module]
		if m == nil || changed[ref.Module] || ref.Index < 0 || ref.Index >= len(m.Providers) {
			return nil
		}
		return m.Providers[ref.Index]
	}
	for _, m := range g.Modules {
		if changed[m.ID] {
			continue
		}
		b := s.Modules[m.ID]
		nodes := slices.Concat(m.Providers, m.Controllers)
		if len(b.Exports) != len(m.Exports) || len(b.Inputs) != len(nodes) {
			continue
		}
		valid := true
		for _, ref := range b.Exports {
			valid = valid && lookup(ref) != nil
		}
		for i, row := range b.Inputs {
			valid = valid && len(row) == len(nodes[i].Params)
			for _, ref := range row {
				valid = valid && lookup(ref) != nil
			}
		}
		if !valid {
			continue
		}
		for i, ref := range b.Exports {
			m.Exports[i].Provider = lookup(ref)
		}
		for i, row := range b.Inputs {
			for _, ref := range row {
				nodes[i].Inputs = append(nodes[i].Inputs, lookup(ref))
			}
		}
		g.reused[m] = true
	}
}
