package compiler

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/tools/go/packages"
)

type decorator struct {
	pkg, key  string
	ambiguous token.Position
	flag      bool
	pos       token.Position
}

type metadataRef struct {
	Package, Key, Value string
	Pos                 token.Position
}

// Use only direct imports, including explicit blank imports. Sorting makes
// ambiguity diagnostics independent of Go map iteration order.
func decorators(p *packages.Package) (map[string]decorator, error) {
	out := map[string]decorator{}
	if err := collectDecorators(p, out); err != nil {
		return nil, err
	}
	for _, path := range slices.Sorted(maps.Keys(p.Imports)) {
		dep := p.Imports[path]
		if dep.Imports[framework+"/route"] == nil {
			continue
		}
		if err := collectDecorators(dep, out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func collectDecorators(p *packages.Package, out map[string]decorator) error {
	local := map[string]token.Position{}
	for _, file := range p.Syntax {
		for _, decl := range file.Decls {
			d, ok := decl.(*ast.GenDecl)
			if !ok || d.Tok != token.VAR {
				continue
			}
			for line, pos := range annotations(p, d.Doc) {
				fields := strings.Fields(line)
				if fields[0] != "@Decorator" {
					continue
				}
				if len(fields) != 2 || !token.IsIdentifier(fields[1]) || !token.IsExported(fields[1]) || len(d.Specs) != 1 {
					return fmt.Errorf("%s: expected @Decorator Name on a single exported key", pos)
				}
				name := "@" + fields[1]
				switch name {
				case "@Controller", "@GET", "@POST", "@PUT", "@DELETE", "@UseGuards", "@UseFilters", "@UseInterceptors", "@UsePipes", "@HttpCode", "@Header", "@Redirect", "@Decorator":
					return fmt.Errorf("%s: reserved annotation %s", pos, name)
				}
				if first, exists := local[name]; exists {
					return fmt.Errorf("%s: duplicate decorator %s, first at %s", pos, name, first)
				}
				local[name] = pos
				spec := d.Specs[0].(*ast.ValueSpec)
				if len(spec.Names) != 1 || !spec.Names[0].IsExported() || len(spec.Values) != 1 {
					return fmt.Errorf("%s: %s requires one exported key", pos, name)
				}
				call, _ := spec.Values[0].(*ast.CallExpr)
				var fn *types.Func
				if call != nil {
					if idx, ok := call.Fun.(*ast.IndexExpr); ok {
						if sel, ok := idx.X.(*ast.SelectorExpr); ok {
							fn, _ = p.TypesInfo.Uses[sel.Sel].(*types.Func)
						}
					}
				}
				typ, _ := types.Unalias(p.TypesInfo.Defs[spec.Names[0]].Type()).(*types.Named)
				if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != framework+"/route" || typ == nil || typ.Obj().Name() != "Key" {
					return fmt.Errorf("%s: %s requires a direct route key constructor", pos, name)
				}
				arg := typ.TypeArgs().At(0)
				flag := fn.Name() == "ScalarKey" && types.Identical(arg, types.Typ[types.Bool])
				if !flag && !(fn.Name() == "ListKey" && types.Identical(arg, types.NewSlice(types.Typ[types.String]))) {
					return fmt.Errorf("%s: %s requires ScalarKey[bool] or ListKey[string]", pos, name)
				}
				if first, exists := out[name]; exists {
					first.ambiguous = pos
					out[name] = first
				} else {
					out[name] = decorator{pkg: p.PkgPath, key: spec.Names[0].Name, flag: flag, pos: pos}
				}
			}
		}
	}
	return nil
}

func (d decorator) parse(line string, at token.Position, refs *[]metadataRef) error {
	name := strings.Fields(line)[0]
	if d.ambiguous.IsValid() {
		return fmt.Errorf("%s: ambiguous decorator %s declared at %s and %s", at, name, d.pos, d.ambiguous)
	}
	for _, r := range *refs {
		if r.Package == d.pkg && r.Key == d.key {
			return fmt.Errorf("%s: duplicate %s, first at %s", at, name, r.Pos)
		}
	}
	args := strings.TrimSpace(strings.TrimPrefix(line, name))
	var value string
	if d.flag {
		if args == "" {
			args = "true"
		}
		if args != "true" && args != "false" {
			return fmt.Errorf("%s: %s expects true or false", at, name)
		}
		value = args
	} else {
		parts := strings.Split(args, ",")
		for i, s := range parts {
			s = strings.TrimSpace(s)
			if !token.IsIdentifier(s) || s == "_" {
				return fmt.Errorf("%s: %s expects comma-separated identifiers", at, name)
			}
			parts[i] = strconv.Quote(s)
		}
		value = "[]string{" + strings.Join(parts, ",") + "}"
	}
	*refs = append(*refs, metadataRef{d.pkg, d.key, value, at})
	return nil
}
