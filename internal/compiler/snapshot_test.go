package compiler

import (
	"bytes"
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
	for _, method := range []string{"", "func(*Second) Read(){}", ""} {
		write(t, dir, "other/other.go", base+method)
		full, err := generate(t.Context(), dir)
		if method != "" {
			if err == nil || !strings.Contains(err.Error(), "ambiguous providers") {
				t.Fatalf("expected ambiguity: %v", err)
			}
		} else if err != nil || !bytes.Contains(full, []byte("Inputs:")) {
			t.Fatalf("missing injection: %v", err)
		}
	}
}
