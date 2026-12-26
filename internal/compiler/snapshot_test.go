package compiler

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"
)

// Neither implementation imports the contract. The module that registers both
// candidates must revisit structural matching when either method set changes.
func TestImplicitMethodDelta(t *testing.T) {
	dir := fixture(t)
	write(t, dir, "main.go", `package main
import (
 app "github.com/1111mp/nestix"
 "shop.test/store/api"
 "shop.test/store/other"
)
type First struct{}
func (*First) Read(){}
type Consumer struct{ Reader api.Reader `+"\x60inject:\"\"\x60"+` }
var Root=app.Module{Providers:[]any{First{},other.New,Consumer{}}}
func main(){app.New(Root)}
`)
	write(t, dir, "api/api.go", "package api\ntype Reader interface{ Read() }")
	const base = "package other\ntype Second struct{}\nfunc New()*Second{return &Second{}}\n"
	write(t, dir, "other/other.go", base)
	var s Snapshot
	g, err := loadSnapshot(t.Context(), dir, &s)
	if err != nil || s.Entry == "" {
		t.Fatalf("no snapshot: %v %+v", err, s)
	}
	if _, err = g.render(); err != nil {
		t.Fatal(err)
	}
	for _, method := range []string{"", "func(*Second) Read(){}", ""} {
		write(t, dir, "other/other.go", base+method)
		full, err := generate(t.Context(), dir, defaultWarning)
		dirty := s.affected([]string{filepath.Join(dir, "other/other.go")})
		if len(dirty) != 2 {
			t.Fatalf("dirty: %v", dirty)
		}
		delta, e := s.reload(t.Context(), dirty)
		if method != "" {
			if err == nil || e == nil || e.Error() != err.Error() {
				t.Fatalf("delta: %v vs %v", e, err)
			}

			if err == nil || !strings.Contains(err.Error(), "ambiguous providers") {
				t.Fatalf("expected ambiguity: %v", err)
			}
		} else if delta == nil || e != nil {
			t.Fatalf("reload: %v", e)
		} else if got, e := delta.render(); e != nil || !bytes.Equal(got, full) || err != nil || !bytes.Contains(full, []byte("Inputs:")) {
			t.Fatalf("missing injection: %v", err)
		}
	}
}

func TestModuleReorderAndFallback(t *testing.T) {
	dir := fixture(t)
	const root = `package main
 import (
 app "github.com/1111mp/nestix"
 "shop.test/store/a"
 "shop.test/store/b"
 )
 var Root=app.Module{Imports:[]app.Module{a.M,b.M}}
 func main(){app.New(Root)}
 `
	for _, name := range []string{"a", "b"} {
		write(t, dir, name+"/module.go", "package "+name+`
 import app "github.com/1111mp/nestix"
 type Service struct{}
 type Consumer struct{ S *Service `+"\x60inject:\"\"\x60"+` }
 var M=app.Module{Providers:[]any{Consumer{},Service{}}}
 `)
	}
	write(t, dir, "main.go", root)
	var s Snapshot
	g, err := loadSnapshot(t.Context(), dir, &s)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = g.render(); err != nil {
		t.Fatal(err)
	}
	if s.affected([]string{"unknown.go"}) != nil {
		t.Fatal("unknown edit accepted")
	}
	file := filepath.Join(dir, "main.go")
	dirty := s.affected([]string{file})
	if len(dirty) != 1 {
		t.Fatalf("dirty: %v", dirty)
	}
	for _, imports := range []string{"b.M,a.M", "a.M,b.M"} {
		write(t, dir, "main.go", strings.Replace(root, "a.M,b.M", imports, 1))
		next, err := s.reload(t.Context(), dirty)
		if err != nil || next == nil || len(next.reused) != 2 {
			t.Fatalf("expected two reused modules, got %v: %v", next, err)
		}
		got, err := next.render()
		if err != nil {
			t.Fatal(err)
		}
		want, err := generate(t.Context(), dir, defaultWarning)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("after %s: %s vs %s: %v", imports, got, want, err)
		}
	}
	for _, src := range []string{"//go:build ignore\n\n" + root, strings.Replace(root, "import (", "import (\n_ \"fmt\"", 1)} {
		write(t, dir, "main.go", src)
		if next, _ := s.reload(t.Context(), dirty); next != nil {
			t.Fatal("metadata change accepted")
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if next, _ := s.reload(ctx, dirty); next != nil {
		t.Fatal("cancelled update accepted")
	}
}
