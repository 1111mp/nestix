package compiler

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"iter"
	"path"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/1111mp/nestix/route"
	"golang.org/x/tools/go/packages"
)

type componentRef struct {
	Name string
	Pos  token.Position
}

type endpoint struct {
	response                             route.Response
	path, method, verb                   string
	pos                                  token.Position
	dto                                  *types.Struct
	guards, filters, interceptors, pipes []componentRef
	class, metadata                      []metadataRef
}

func annotations(p *packages.Package, doc *ast.CommentGroup) iter.Seq2[string, token.Position] {
	return func(yield func(string, token.Position) bool) {
		if doc == nil {
			return
		}
		for _, comment := range doc.List {
			raw := strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(comment.Text, "//"), "/*"), "*/")
			for i, line := range strings.Split(raw, "\n") {
				line = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "*"))
				if !strings.HasPrefix(line, "@") {
					continue
				}
				at := p.Fset.Position(comment.Pos())
				at.Line += i
				if !yield(line, at) {
					return
				}
			}
		}
	}
}

// Accept one path annotation plus ordered, repeatable component declarations.
func annotation(p *packages.Package, doc *ast.CommentGroup, defs map[string]decorator, metadata *[]metadataRef, guards, filters, interceptors, pipes *[]componentRef, response *route.Response, allowed ...string) (string, string, token.Position, error) {
	var value, name string
	var pos token.Position
	for line, at := range annotations(p, doc) {
		fields := strings.Fields(line)
		if d, ok := defs[fields[0]]; ok {
			if err := d.parse(line, at, metadata); err != nil {
				return "", "", at, err
			}
			continue
		}
		if response != nil {
			switch fields[0] {
			case "@HttpCode", "@Redirect", "@Header":
				if err := parseResponse(response, fields, line); err != nil {
					return "", "", at, fmt.Errorf("%s: %w", at, err)
				}
				continue
			}
		}
		var refs *[]componentRef
		switch fields[0] {
		case "@UseGuards":
			refs = guards
		case "@UseFilters":
			refs = filters
		case "@UsePipes":
			refs = pipes
		case "@UseInterceptors":
			refs = interceptors
		}
		if refs != nil {
			for name := range strings.SplitSeq(strings.TrimPrefix(line, fields[0]), ",") {
				name = strings.TrimSpace(name)
				qual, typ, qualified := strings.Cut(name, ".")
				if !token.IsIdentifier(qual) || qual == "_" || qualified && (!token.IsIdentifier(typ) || !token.IsExported(typ)) {
					return "", "", at, fmt.Errorf("%s: invalid %s reference %q", at, fields[0], name)
				}
				*refs = append(*refs, componentRef{name, at})
			}
			continue
		}
		if len(fields) != 2 || !slices.Contains(allowed, fields[0]) || !validPath(fields[1]) {
			return "", "", at, fmt.Errorf("%s: unsupported annotation %q, expected %s /path", at, line, strings.Join(allowed, " or "))
		}
		if value != "" {
			return "", "", at, fmt.Errorf("%s: duplicate %s, first at %s\n  hint: keep one %s annotation on this declaration", at, name, pos, name)
		}
		name, value, pos = fields[0], fields[1], at
	}
	return name, value, pos, nil
}

func validPath(s string) bool {
	if !strings.HasPrefix(s, "/") || strings.ContainsAny(s, "*?#") || strings.Contains(s, "//") {
		return false
	}
	for _, part := range strings.Split(s, "/") {
		if part == "." || part == ".." || part == ":" || strings.Contains(strings.TrimPrefix(part, ":"), ":") {
			return false
		}
	}
	return true
}

type routeIndex map[string]*routeNode // HTTP verb -> root

type routeNode struct {
	children   map[string]*routeNode
	paramName  string
	firstParam *endpoint
	end        *endpoint
}

// add returns the earliest conflicting route in declaration order. Static
// siblings can coexist with a parameter. All routes using that parameter
// must agree on its name, even when their remaining segments differ.
func (idx routeIndex) add(r *endpoint) *endpoint {
	node := idx[r.verb]
	if node == nil {
		node = &routeNode{}
		idx[r.verb] = node
	}
	// Keep the final empty segment: /items and /items/ are distinct.
	for part := range strings.SplitSeq(strings.TrimPrefix(r.path, "/"), "/") {
		if strings.HasPrefix(part, ":") {
			if node.firstParam == nil {
				node.paramName, node.firstParam = part, r
			} else if node.paramName != part {
				return node.firstParam
			}
		}
		if node.children == nil {
			node.children = make(map[string]*routeNode)
		}
		if node.children[part] == nil {
			node.children[part] = &routeNode{}
		}
		node = node.children[part]
	}
	if node.end != nil {
		return node.end
	}
	node.end = r
	return nil
}

func receiver(t types.Type) (*types.Named, bool) {
	t = types.Unalias(t)
	ptr, ok := t.(*types.Pointer)
	if ok {
		t = types.Unalias(ptr.Elem())
	}
	named, _ := t.(*types.Named)
	return named, ok
}

func signature(f *types.Func) bool {
	s := f.Signature()
	if !f.Exported() || s.Variadic() || s.Params().Len() != 2 || s.Results().Len() != 2 {
		return false
	}
	ctx, ok := types.Unalias(s.Params().At(0).Type()).(*types.Named)
	_, dto := s.Params().At(1).Type().Underlying().(*types.Struct)
	return ok && ctx.Obj().Pkg() != nil && ctx.Obj().Pkg().Path() == "context" && ctx.Obj().Name() == "Context" && dto && types.Identical(s.Results().At(1).Type(), types.Universe.Lookup("error").Type())
}

func discover(p *packages.Package, t *types.Named, ptr bool) ([]endpoint, error) {
	defs, err := decorators(p)
	if err != nil {
		return nil, err
	}
	var class []metadataRef
	var common, commonFilters, commonInterceptors, commonPipes []componentRef
	var prefix string
	var routes []endpoint
	for _, file := range p.Syntax {
		for _, decl := range file.Decls {
			switch d := decl.(type) {
			case *ast.GenDecl:
				if d.Tok != token.TYPE {
					continue
				}
				for _, spec := range d.Specs {
					ts := spec.(*ast.TypeSpec)
					if p.TypesInfo.Defs[ts.Name] != t.Obj() {
						continue
					}
					doc := ts.Doc
					if doc == nil {
						doc = d.Doc
					}
					var err error
					_, prefix, _, err = annotation(p, doc, defs, &class, &common, &commonFilters, &commonInterceptors, &commonPipes, nil, "@Controller")
					if err != nil {
						return nil, err
					}
				}
			case *ast.FuncDecl:
				if d.Recv == nil {
					continue
				}
				f, _ := p.TypesInfo.Defs[d.Name].(*types.Func)
				if f == nil {
					continue
				}
				recv, pointer := receiver(f.Signature().Recv().Type())
				if recv != t {
					continue
				}
				var guards, filters, interceptors, pipes []componentRef
				var metadata []metadataRef
				var response route.Response
				tag, sub, at, err := annotation(p, d.Doc, defs, &metadata, &guards, &filters, &interceptors, &pipes, &response, "@GET", "@POST", "@PUT", "@DELETE")
				if err != nil {
					return nil, err
				}
				if sub == "" && (response.Status != 0 || len(response.Headers) > 0) {
					return nil, fmt.Errorf("%s: response annotation requires HTTP annotation", p.Fset.Position(d.Pos()))
				}
				if sub == "" && len(metadata) > 0 {
					return nil, fmt.Errorf("%s: decorator requires HTTP annotation", metadata[0].Pos)
				}
				if sub == "" && len(guards) > 0 {
					return nil, fmt.Errorf("%s: @UseGuards requires HTTP annotation", guards[0].Pos)
				}
				if sub == "" && len(pipes) > 0 {
					return nil, fmt.Errorf("%s: @UsePipes requires HTTP annotation", pipes[0].Pos)
				}
				if sub == "" && len(interceptors) > 0 {
					return nil, fmt.Errorf("%s: @UseInterceptors requires HTTP annotation", interceptors[0].Pos)
				}
				if sub == "" && len(filters) > 0 {
					return nil, fmt.Errorf("%s: @UseFilters requires HTTP annotation", filters[0].Pos)
				}
				if sub == "" {
					continue
				}
				if pointer && !ptr || !signature(f) {
					return nil, fmt.Errorf("%s: %s: expected accessible exported handler (context.Context, struct DTO) (result, error)", at, f.FullName())
				}
				dto := f.Signature().Params().At(1).Type().Underlying().(*types.Struct)
				routes = append(routes, endpoint{response: response, metadata: metadata, guards: guards, filters: filters, interceptors: interceptors, pipes: pipes, dto: dto, path: sub, method: f.Name(), verb: tag[1:], pos: at})
			}
		}
	}
	if prefix == "" {
		return nil, fmt.Errorf("%s: %s: missing @Controller /path", p.Fset.Position(t.Obj().Pos()), t)
	}
	if len(routes) == 0 {
		return nil, fmt.Errorf("%s: %s: missing HTTP annotation (e.g. @GET /path)", p.Fset.Position(t.Obj().Pos()), t)
	}
	for i, r := range routes {
		joined := path.Join(prefix, r.path)
		if strings.HasSuffix(r.path, "/") && joined != "/" {
			joined += "/"
		}
		routes[i].class = class
		routes[i].path = joined
		routes[i].interceptors = slices.Concat(commonInterceptors, r.interceptors)
		routes[i].pipes = slices.Concat(commonPipes, r.pipes)
		routes[i].filters = slices.Concat(commonFilters, r.filters)
		routes[i].guards = slices.Concat(common, r.guards)
	}
	return routes, nil
}

func (g *Graph) endpoints() (map[*Constructor][]endpoint, error) {
	pkgs := map[*types.Package]*packages.Package{}
	packages.Visit([]*packages.Package{g.entry}, func(p *packages.Package) bool { pkgs[p.Types] = p; return true }, nil)
	result := map[*Constructor][]endpoint{}
	seen := routeIndex{}
	for _, m := range g.Modules {
		for _, c := range m.Controllers {
			t, ptr := receiver(c.Result)
			if t == nil || t.TypeArgs().Len() != 0 || pkgs[t.Obj().Pkg()] == nil || t.Obj().Pkg() != g.entry.Types && !t.Obj().Exported() {
				return nil, fmt.Errorf("%s: expected accessible non-generic controller, got %s", c.Pos, c.Result)
			}
			routes, err := g.controllerRoutes(pkgs[t.Obj().Pkg()], t, ptr)
			if err != nil {
				return nil, err
			}
			for i := range routes {
				r := &routes[i]
				if err := checkBindingTags(g.entry.Fset, r); err != nil {
					return nil, err
				}
				if prev := seen.add(r); prev != nil {
					hint := "change one @" + r.verb + " path or @Controller prefix so the full paths differ"
					if r.path != prev.path {
						hint = "use the same parameter name at the shared path segment and keep full paths distinct"
					}
					return nil, fmt.Errorf("%s: %s %s conflicts with %s %s at %s\n  hint: %s", r.pos, r.verb, r.path, prev.verb, prev.path, prev.pos, hint)
				}
			}
			result[c] = routes
		}
	}
	if g.warn != nil {
		g.checkWarnings(pkgs, result)
	}
	return result, nil
}

// Check both freshly discovered and snapshot-restored DTOs, independently
// of optional warnings and the selected generation layout.
func checkBindingTags(fs *token.FileSet, r *endpoint) error {
	for i := range r.dto.NumFields() {
		f := r.dto.Field(i)
		if !f.Exported() {
			continue
		}
		tag := reflect.StructTag(r.dto.Tag(i))
		query, _, _ := strings.Cut(tag.Get("query"), ",")
		uri, _, _ := strings.Cut(tag.Get("uri"), ",")
		if query != "" && query != "-" && uri != "" && uri != "-" {
			at := fs.Position(f.Pos())
			if !at.IsValid() {
				at = r.pos
			}
			return fmt.Errorf("%s: field %s has conflicting query %q and uri %q tags; choose one source", at, f.Name(), query, uri)
		}
	}
	return nil
}

func parseResponse(v *route.Response, fields []string, line string) error {
	switch fields[0] {
	case "@Header":
		if len(fields) < 3 {
			return fmt.Errorf("@Header requires name and value")
		}
		rest := strings.TrimSpace(strings.TrimPrefix(line, fields[0]))
		value := strings.TrimSpace(strings.TrimPrefix(rest, fields[1]))
		v.Headers = append(v.Headers, [2]string{fields[1], value})
	case "@HttpCode", "@Redirect":
		if v.Status != 0 {
			return fmt.Errorf("duplicate or conflicting @HttpCode / @Redirect")
		}
		if len(fields) < 2 || len(fields) > 3 || fields[0] == "@HttpCode" && len(fields) != 2 {
			return fmt.Errorf("invalid %s arguments", fields[0])
		}
		if fields[0] == "@Redirect" {
			v.Redirect = fields[1]
			v.Status = 302
		}
		if fields[0] == "@HttpCode" || len(fields) == 3 {
			raw := fields[len(fields)-1]
			n, err := strconv.Atoi(raw)
			if err != nil || len(raw) != 3 || n < 100 {
				return fmt.Errorf("invalid %s status", fields[0])
			}
			v.Status = n
		}
	}
	return v.Validate()
}
