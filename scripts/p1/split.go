//go:build ignore

// Compiled only in the benchmark's temporary compiler copy.
package compiler

import (
	"context"
	"encoding/json"
	"fmt"
	"go/format"
	"go/types"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

type unit struct {
	imports, body strings.Builder
	aliases       map[string]string
	count         int
}

func (u *unit) use(path string) string {
	if name := u.aliases[path]; name != "" {
		return name
	}
	name := fmt.Sprintf("p%d", len(u.aliases))
	fmt.Fprintf(&u.imports, "%s %q\n", name, path)
	u.aliases[path] = name
	return name
}

func newUnit(name string) *unit {
	u := &unit{aliases: map[string]string{framework: "nestix"}}
	fmt.Fprintf(&u.imports, "%spackage %s\nimport (\nnestix %q\n", header, name, framework)
	return u
}

// The root supplies global dependency indices. Leaf functions are numbered
// locally so inserting a provider elsewhere does not invalidate every leaf.
func (g *Graph) renderDev(display *Display) ([]byte, error) {
	routes, err := g.endpoints()
	if err != nil {
		return nil, err
	}
	if display != nil {
		*display = Display{Modules: g.moduleNames(), Handlers: map[string]string{}}
	}
	root := newUnit("main")
	units := map[string]*unit{virtual: root}
	root.body.WriteString("func init(){nestix.InstallV1([]nestix.NodeV1{\n")
	ids := map[*Constructor]int{}
	for i, c := range g.Order {
		ids[c] = i
		inputs := make([]string, len(c.Inputs))
		for j, dep := range c.Inputs {
			inputs[j] = strconv.Itoa(ids[dep])
		}
		args := strings.Join(inputs, ",")
		u := root
		if c.Module.Package != g.entry {
			dir := ".nestix/p1/m" + digest([]byte(c.Module.ID))[:24]
			path := dir + "/assembly.go"
			u = units[path]
			if u == nil {
				u = newUnit("nodes")
				units[path] = u
			}
			alias := root.use(g.entry.PkgPath + "/" + dir)
			fmt.Fprintf(&root.body, "%s.N%d(%s),\n", alias, u.count, args)
			fmt.Fprintf(&u.body, "func N%d(inputs ...int)nestix.NodeV1{return nestix.NodeV1{Inputs:inputs,", u.count)
			u.count++
		} else {
			root.body.WriteString("{")
			if args != "" {
				fmt.Fprintf(&root.body, "Inputs:[]int{%s},", args)
			}
		}
		qualify := func(p *types.Package) string {
			if p == g.entry.Types {
				return ""
			}
			return u.use(p.Path())
		}
		expr, err := c.expression(qualify)
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(&u.body, "New:%s,", expr)
		if rs := routes[c]; len(rs) > 0 {
			t, ptr := receiver(c.Result)
			var typ types.Type = t
			if ptr {
				typ = types.NewPointer(t)
			}
			r := u.use(framework + "/route")
			fmt.Fprintf(&u.body, "Routes:func(v any)[]%s.Route{c:=v.(%s);return []%s.Route{\n", r, types.TypeString(typ, qualify), r)
			for _, ep := range rs {
				pattern := ep.path
				if ep.verb != "GET" {
					pattern = ep.verb + " " + pattern
				}
				if display != nil {
					display.Handlers[pattern] = types.TypeString(t, func(p *types.Package) string {
						if p == g.entry.Types {
							return ""
						}
						return p.Name()
					}) + "." + ep.method
				}
				fmt.Fprintf(&u.body, "%s.Of(%q,c.%s),\n", r, pattern, ep.method)
			}
			u.body.WriteString("}},")
		}
		if u == root {
			u.body.WriteString("},\n")
		} else {
			u.body.WriteString("}}\n")
		}
	}
	root.body.WriteString("})}")
	files := map[string][]byte{}
	for path, u := range units {
		src, err := format.Source([]byte(u.imports.String() + ")\n" + u.body.String()))
		if err != nil {
			return nil, err
		}
		files[path] = src
	}
	return json.Marshal(files)
}

type manifest struct{ Replace map[string]string }

const current = ".nestix/p1.json"

func cachedAssembly(dir, key string) []byte {
	data, err := os.ReadFile(filepath.Join(dir, current))
	var m manifest
	if err != nil || json.Unmarshal(data, &m) != nil {
		return nil
	}
	files := map[string][]byte{}
	for path, file := range m.Replace {
		if !filepath.IsLocal(file) || !strings.HasPrefix(filepath.ToSlash(file), ".nestix/p1-stage-") {
			return nil
		}
		src, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil {
			return nil
		}
		files[path] = src
	}
	src, err := json.Marshal(files)
	if err != nil || digest(src) != key {
		return nil
	}
	return src
}

// Single writer, disposable fixtures only. Switching one overlay exposes the
// entire validated revision. No path from a manifest is used for deletion.
func publish(ctx context.Context, dir string, src []byte, output string) (string, error) {
	var files map[string][]byte
	if err := json.Unmarshal(src, &files); err != nil {
		return "", err
	}
	// The experiment may clean its own stages only in isolated lab fixtures.
	lab := os.Getenv("NESTIX_P1_LAB")
	if !filepath.IsAbs(lab) || filepath.Dir(dir) != lab {
		return "", fmt.Errorf("P1 requires a disposable lab fixture")
	}
	base := filepath.Join(dir, ".nestix")
	if err := os.MkdirAll(base, 0755); err != nil {
		return "", err
	}
	if info, err := os.Lstat(base); err != nil || !info.IsDir() {
		return "", fmt.Errorf("invalid P1 directory")
	}
	old, err := os.ReadDir(base)
	if err != nil {
		return "", err
	}
	stage, err := os.MkdirTemp(base, "p1-stage-")
	if err != nil {
		return "", err
	}
	committed := false
	defer func() {
		if !committed {
			os.RemoveAll(stage)
		}
	}()
	m := manifest{map[string]string{}}
	for path, data := range files {
		if _, err := os.Lstat(filepath.Join(dir, path)); !os.IsNotExist(err) {
			return "", fmt.Errorf("reserved path %s", path)
		}
		name := digest([]byte(path)) + ".go"
		if err := os.WriteFile(filepath.Join(stage, name), data, 0644); err != nil {
			return "", err
		}
		m.Replace[path] = filepath.Join(".nestix", filepath.Base(stage), name)
	}
	spec, err := json.Marshal(m)
	if err != nil {
		return "", err
	}
	check := filepath.Join(stage, "check.json")
	if err := os.WriteFile(check, spec, 0644); err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, "go", "build", "-trimpath", "-mod=readonly", "-overlay="+check, "-o", output, ".")
	cmd.Dir = dir
	if log, err := cmd.CombinedOutput(); err != nil {
		return "", buildFailure{fmt.Errorf("%w: %s", err, log)}
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	dst := filepath.Join(dir, current)
	if err := os.Rename(check, dst); err != nil {
		return "", err
	}
	committed = true
	for _, d := range old {
		if d.IsDir() && strings.HasPrefix(d.Name(), "p1-stage-") {
			if err := os.RemoveAll(filepath.Join(base, d.Name())); err != nil {
				return "", err
			}
		}
	}
	return filepath.Abs(dst)
}
