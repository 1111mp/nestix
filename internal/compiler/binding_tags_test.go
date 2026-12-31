package compiler

import (
	"strings"
	"testing"
)

func TestBindingTagConflict(t *testing.T) {
	dir := fixture(t)
	const src = `package main
import (
 "context"
 app "github.com/1111mp/nestix"
)
type Input struct {
 ID string ` + "\x60query:\"q,omitempty\" uri:\"id\"\x60" + `
 Skip string ` + "\x60query:\"skip\" uri:\"-\"\x60" + `
}
// @Controller /users
type Controller struct{}
// @PUT /:id
func (*Controller) Update(context.Context,Input)(string,error){return "",nil}
var Root=app.Module{Controllers:[]any{Controller{}}}
func main(){app.New(Root)}
`
	queries := []string{"q,omitempty", "-", "", ",omitempty"}
	for i, query := range queries {
		write(t, dir, caseName(i)+"/main.go", strings.Replace(src, "q,omitempty", query, 1))
	}
	entries := loadEntries(t, dir)
	for i, query := range queries {
		g, err := entries.analyzeCase(t, i)
		if err != nil {
			t.Fatal(err)
		}
		for _, modular := range []bool{false, true} {
			for _, warn := range []func(string){nil, func(string) {}} {
				g.warn = warn
				_, err := g.renderFiles(nil, modular)
				if query == "q,omitempty" {
					if err == nil || !strings.Contains(err.Error(), "main.go:7:") || !strings.Contains(err.Error(), `field ID has conflicting query "q" and uri "id"`) {
						t.Fatalf("modular=%t warn=%t: %v", modular, warn != nil, err)
					}
				} else if err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}
