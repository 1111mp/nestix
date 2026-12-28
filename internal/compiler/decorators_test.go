package compiler

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func decoratorFixture(t *testing.T) (string, string) {
	dir := fixture(t)
	for _, name := range []string{"main.go", "policy/keys.go", "catalog/module.go"} {
		write(t, dir, name, readSource(t, "testdata/decorators/"+name))
	}
	write(t, dir, "main_test.go", readSource(t, "testdata/decorators/main_test.go"))
	src := readSource(t, "testdata/decorators/orders/module.go")
	write(t, dir, "orders/module.go", src)
	return dir, src
}

func TestLayoutDecoratorHTTP(t *testing.T) {
	for _, layout := range []string{"single", "modular"} {
		t.Run(layout, func(t *testing.T) {
			dir, src := decoratorFixture(t)
			probe := handlerProbe(t, dir)
			modular := layout == "modular"
			var snap Snapshot
			g, err := loadSnapshot(t.Context(), dir, &snap)
			if err != nil || snap.Entry == "" {
				t.Fatalf("snapshot: %v", err)
			}
			after := strings.Replace(src, "@Roles staff, manager", "@Roles auditor, manager", 1)
			if BusinessEdit("orders/module.go", src, after) {
				t.Fatal("annotation bypassed generator")
			}
			keys := readSource(t, "testdata/decorators/policy/keys.go")
			// Move the declaration with its original LF or CRLF line ending.
			const marker = "// @Decorator Roles"
			before, rest, found := strings.Cut(keys, marker)
			eol, rest, line := strings.Cut(rest, "\n")
			if !found || !line || (eol != "" && eol != "\r") || !strings.Contains(rest, "var Alternate") {
				t.Fatal("cannot relocate @Decorator Roles in policy fixture")
			}
			rebound := before + strings.Replace(rest, "var Alternate", marker+eol+"\nvar Alternate", 1)
			if BusinessEdit("policy/keys.go", keys, rebound) {
				t.Fatal("declaration bypassed generator")
			}
			var prior string
			for i, file := range []string{"", "orders/module.go", "policy/keys.go", "main.go"} {
				if i > 0 {
					if i == 1 {
						write(t, dir, file, after)
					} else if i == 2 {
						write(t, dir, file, rebound)
					} else {
						write(t, dir, file, readSource(t, filepath.Join(dir, file))+"\n// unrelated\n")
					}
					data, err := json.Marshal(snap)
					if err != nil {
						t.Fatal(err)
					}
					snap = Snapshot{}
					if err = json.Unmarshal(data, &snap); err != nil {
						t.Fatal(err)
					}
					dirty := snap.affected([]string{filepath.Join(dir, file)})
					if dirty["shop.test/store/orders"] != (i < 3) || dirty["shop.test/store/catalog"] != (i < 3) {
						t.Fatal(dirty)
					}
					g, err = snap.reload(t.Context(), dirty)
					if err != nil || g == nil {
						t.Fatalf("reload: %v", err)
					}
				}
				files, err := g.renderFiles(nil, modular)
				if err != nil {
					t.Fatal(err)
				}
				digest := files.key(modular)
				if i > 0 && (digest == prior) != (i == 3) {
					t.Fatalf("unexpected digest after %s", file)
				}
				overlay, err := publishFiles(t.Context(), dir, files, os.DevNull, modular)
				if err != nil {
					t.Fatal(err)
				}
				if readCache(dir, digest, modular) == nil || i > 0 && i < 3 && readCache(dir, prior, modular) != nil {
					t.Fatal("cache mismatch")
				}
				prior = digest
				var m manifest
				if err = json.Unmarshal([]byte(readSource(t, overlay)), &m); err != nil {
					t.Fatal(err)
				}
				for k, v := range probe {
					m.Replace[k] = v
				}
				write(t, dir, "probe.json", string(m.bytes()))
				cmd := exec.CommandContext(t.Context(), "go", "test", "-count=1", "-timeout=30s", "-overlay=probe.json", "-mod=readonly", ".")
				cmd.Dir = dir
				cmd.Env = append(cmd.Environ(), fmt.Sprintf("EDITED=%t", i > 0), fmt.Sprintf("REBOUND=%t", i >= 2))
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("%v: %s", err, out)
				}
				t.Logf("step %d digest %.12s: 12 HTTP assertions and startup conflict passed", i, digest)
			}
		})
	}
}

func TestDecoratorDiagnostics(t *testing.T) {
	dir, src := decoratorFixture(t)
	for _, tc := range []struct{ old, new, want string }{
		{"@Roles staff, manager", "@Roles staff,,manager", "expects comma-separated"},
		{"@Roles staff, manager", "@Roles", "expects comma-separated"},
		{"@Public false", "@Public maybe", "expects true or false"},
		{"@Decorator Public", "@Decorator Roles", "ambiguous decorator"},
		{"@Decorator Public", "@Decorator Public\n// @Decorator Public", "duplicate decorator"},
		{"@Decorator Public", "@Decorator GET", "reserved annotation"},
		{"@Roles staff, manager", "@Roles staff\n// @Roles manager", "duplicate @Roles"},
		{"@Roles staff, manager", "@Roels staff", "unsupported annotation"},
		{"@GET /list", "List", "requires HTTP annotation"},
		{"var denied", "// @Decorator Level\nvar Level = route.ScalarKey[int](\"level\")\n\nvar denied", "requires ScalarKey"},
	} {
		next := strings.Replace(src, tc.old, tc.new, 1)
		line := strings.Count(src[:strings.Index(src, tc.old)], "\n") + 1
		if tc.want == "ambiguous decorator" {
			line = strings.Count(src[:strings.Index(src, "@Roles admin")], "\n") + 1
		}
		if tc.want == "duplicate decorator" || tc.want == "duplicate @Roles" || tc.want == "requires HTTP annotation" {
			line++
		}
		write(t, dir, "orders/module.go", next)
		g, err := Analyze(dir)
		if err != nil {
			t.Fatal(err)
		}
		_, err = g.render()
		if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), fmt.Sprintf("module.go:%d:", line)) {
			t.Fatalf("%s: want %s at %d, got %v", tc.new, tc.want, line, err)
		}
		t.Log(err)
	}
}
