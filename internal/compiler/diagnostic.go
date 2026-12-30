package compiler

import (
	"fmt"
	"go/types"
	"slices"
	"strings"
)

// Inspect only reachable declarations, and only after resolution failed.
// A structural match is evidence for a suggestion, never an injection edge.
func (m *Module) visibilityHint(t types.Type) string {
	if !exportable(t) {
		return ""
	}
	var candidates []*Module
	for _, source := range m.known {
		if source == m {
			continue
		}
		if slices.Contains(m.scope, source) {
			if len(source.local(t)) == 1 {
				candidates = append(candidates, source)
			}
			continue
		}
		for _, ex := range source.Exports {
			if types.Identical(ex.Type, t) {
				candidates = append(candidates, source)
				break
			}
		}
	}
	switch len(candidates) {
	case 0:
		return ""
	case 1:
		source := candidates[0]
		if slices.Contains(m.scope, source) {
			// Exporting a consumer-owned interface from its dependency can
			// introduce a Go import cycle. Keep the contract on the provider
			// side or in a package both modules can import.
			if n, ok := types.Unalias(t).(*types.Named); ok && types.IsInterface(n) &&
				n.Obj().Pkg() == m.Package.Types && source.Package.PkgPath != m.Package.PkgPath {
				return fmt.Sprintf("not exported: %s requires %s; use an interface defined in %s or a shared package, export it in %s.Exports and inject that exact type", m.ID, t, source.Package.PkgPath, source.ID)
			}
			return fmt.Sprintf("not exported: add the exact type %s to %s.Exports for %s", t, source.ID, m.ID)
		}
		if source.dynamic != nil || importsModule(source, m, map[*Module]bool{}) {
			return fmt.Sprintf("outside scope: %s exports %s; move the shared provider to a separate static module imported by %s", source.ID, t, m.ID)
		}
		return fmt.Sprintf("not imported: add %s directly to %s.Imports", source.ID, m.ID)
	default:
		names := make([]string, len(candidates))
		for i, source := range candidates {
			names[i] = source.ID
		}
		slices.Sort(names)
		return fmt.Sprintf("multiple candidate modules: %s; check which module should provide %s and avoid circular imports", strings.Join(names, ", "), t)
	}
}

func importsModule(from, target *Module, seen map[*Module]bool) bool {
	if from == target {
		return true
	}
	if seen[from] {
		return false
	}
	seen[from] = true
	for _, child := range from.Imports {
		if importsModule(child, target, seen) {
			return true
		}
	}
	return false
}
