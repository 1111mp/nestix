package generate

import (
	"fmt"
	"go/ast"
	"go/token"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"golang.org/x/tools/go/packages"
)

type endpoint struct {
	method, path, handler, at string
	status                    int
	fn                        *ast.FuncDecl
}

var (
	static    = regexp.MustCompile("^[a-zA-Z0-9_-]+$")
	param     = regexp.MustCompile("^:[a-zA-Z_][a-zA-Z_0-9]*$")
	directive = regexp.MustCompile(`^@(Controller|GET|POST)[ \t]+([^ \t]+)(?:[ \t]+(200|201))?$`)
)

func location(root string, p *packages.Package, pos token.Pos) string {
	v := p.Fset.PositionFor(pos, false)
	rel, _ := filepath.Rel(root, v.Filename)
	return fmt.Sprintf("%s:%d", filepath.ToSlash(rel), v.Line)
}

func validPath(path string, prefix bool) bool {
	if path == "/" {
		return true
	}
	if !strings.HasPrefix(path, "/") {
		return false
	}
	seen := map[string]bool{}
	for _, s := range strings.Split(path[1:], "/") {
		if static.MatchString(s) {
			continue
		}
		if prefix || !param.MatchString(s) || seen[s] {
			return false
		}
		seen[s] = true
	}
	return true
}

type annotations struct {
	prefix, prefixAt string
	routes           []endpoint
}

func (a *annotations) readFile(root string, p *packages.Package, f *ast.File) error {
	methods := map[*ast.CommentGroup]*ast.FuncDecl{}
	controllers := map[*ast.CommentGroup]bool{}
	for _, decl := range f.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Recv != nil {
				methods[d.Doc] = d
			}
		case *ast.GenDecl:
			for _, s := range d.Specs {
				if t, ok := s.(*ast.TypeSpec); ok && t.Name.Name == "Controller" {
					controllers[t.Doc] = true
					if !d.Lparen.IsValid() {
						controllers[d.Doc] = true
					}
				}
			}
		}
	}
	for _, group := range f.Comments {
		first := ""
		for _, c := range group.List {
			if strings.HasPrefix(c.Text, "/*") {
				for i, line := range strings.Split(strings.TrimPrefix(c.Text, "/*"), "\n") {
					if strings.HasPrefix(strings.TrimLeft(line, " \t*"), "@") {
						return fmt.Errorf("%s: block directive; use // @GET /", location(root, p, p.Fset.File(c.Pos()).LineStart(p.Fset.PositionFor(c.Pos(), false).Line+i)))
					}
				}
				continue
			}
			line := strings.TrimSpace(strings.TrimPrefix(c.Text, "//"))
			if !strings.HasPrefix(line, "@") {
				continue
			}
			at := location(root, p, c.Pos())
			m := directive.FindStringSubmatch(line)
			if m == nil || !validPath(m[2], m[1] == "Controller") || m[1] == "Controller" && m[3] != "" || m[1] == "GET" && m[3] == "201" {
				return fmt.Errorf("%s: invalid %q; use // @Controller /users, // @GET /:id 200 or // @POST / 201", at, line)
			}
			if m[1] == "Controller" {
				if !controllers[group] {
					return fmt.Errorf("%s: put // @Controller /users above type Controller", at)
				}
				if a.prefixAt != "" {
					return fmt.Errorf("%s: duplicate prefix at %s; keep one // @Controller /users", at, a.prefixAt)
				}
				a.prefix, a.prefixAt = strings.TrimSuffix(m[2], "/"), at
				continue
			}
			fn := methods[group]
			if fn == nil {
				return fmt.Errorf("%s: place // @GET / on a Controller method", at)
			}
			if first != "" {
				return fmt.Errorf("%s: duplicate directive at %s; keep one // @GET /", at, first)
			}
			first = at
			status := 200
			if m[3] == "201" {
				status = 201
			}
			a.routes = append(a.routes, endpoint{m[1], m[2], fn.Name.Name, at, status, fn})
		}
	}
	return nil
}

func scan(root string, p *packages.Package) ([]endpoint, error) {
	var a annotations
	for _, f := range p.Syntax {
		if ast.IsGenerated(f) {
			continue
		}
		if err := a.readFile(root, p, f); err != nil {
			return nil, err
		}
	}
	for i := range a.routes {
		r := &a.routes[i]
		if a.prefix != "" {
			r.path = a.prefix + strings.TrimSuffix(r.path, "/")
		}
		for _, other := range a.routes[:i] {
			if r.method == other.method && conflict(r.path, other.path) {
				return nil, fmt.Errorf("%s: %s %s conflicts with %s %s; choose a distinct path, e.g. // @%s /other", r.at, r.method, r.path, other.at, other.path, r.method)
			}
		}
	}
	for _, r := range a.routes {
		if err := validate(root, p, r); err != nil {
			return nil, err
		}
	}
	sort.Slice(a.routes, func(i, j int) bool {
		x, y := a.routes[i], a.routes[j]
		if x.path == y.path {
			return x.method < y.method
		}
		return x.path < y.path
	})
	return a.routes, nil
}

// Gin shares a single named wildcard edge at each node for each HTTP verb.
func conflict(x, y string) bool {
	if x == y {
		return true
	}
	a, b := strings.Split(x, "/"), strings.Split(y, "/")
	for i := 0; i < min(len(a), len(b)); i++ {
		if a[i] != b[i] {
			return strings.HasPrefix(a[i], ":") && strings.HasPrefix(b[i], ":")
		}
	}
	return false
}
