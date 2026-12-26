package compiler

import (
	"bytes"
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
 app "github.com/1111mp/gin-app"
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
		full, err := generate(t.Context(), dir)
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
