package compiler

import (
	"bytes"
	"strings"
	"testing"
)

func TestWarningSuggestions(t *testing.T) {
	for key, want := range map[string]string{
		"requried": "required", "reqired": "required", "requiredd": "required",
		"requxred": "required", "mni": "min", "mix": "", "required": "", "omitnil": "",
		"custom_rule": "", "uuid3": "", "alphaunicode": "", "numeric": "",
	} {
		if got := bindingSuggestion(key); got != want {
			t.Errorf("%s: got %q, want %q", key, got, want)
		}
	}
}

func TestSourceWarnings(t *testing.T) {
	dir := fixture(t)
	src := `package main
import (
 "context"
 app "github.com/1111mp/gin-app"
 "github.com/go-playground/validator/v10"
)
type Service struct{}
// @Controller /unused
type Misplaced struct{}
// @GET /list
func (*Misplaced) List(context.Context,struct{})(string,error){return "",nil}
// @Controller /:team
type Controller struct {
 Service *Service ` + "\x60injcet:\"\"\x60" + `
 Custom *Service ` + "\x60injector:\"\" injec:\"custom\"\x60" + `
 Other string ` + "\x60injcet:\"\"\x60" + `
}
type Input struct {
 ID string ` + "\x60uri:\"other\" binding:\"omitempty,requried|custom\"\x60" + `
 Team string ` + "\x60uri:\"team\"\x60" + `
 Tenant string ` + "\x60uri:\"tenant\"\x60" + `
 Item string ` + "\x60uri:\"item\" binding:\"emial,requird,uuid3\"\x60" + `
 Skip string ` + "\x60uri:\"-\"\x60" + `
}
// @GET /:item
func (*Controller) Get(context.Context,Input)(string,error){return "",nil}
// @POST /search
func (*Controller) Search(context.Context,Input)(string,error){return "",nil}
type Manual struct { Dep *Service ` + "\x60injcet:\"\"\x60" + ` }
func NewManual(s *Service)*Manual{panic("never execute")}
var Root=app.Module{Providers:[]any{Service{},Misplaced{},NewManual},Controllers:[]any{Controller{}}}
func main(){
 v:=validator.New()
 v.RegisterAlias("emial","email")
 const rule="requird"
 v.RegisterValidation(rule,func(validator.FieldLevel)bool{return true})
 app.New(Root).SetGlobalPrefix("/:tenant")
}
`
	write(t, dir, "main.go", src)
	g, err := Analyze(dir)
	if err != nil {
		t.Fatal(err)
	}
	before, err := g.render()
	if err != nil {
		t.Fatal(err)
	}
	var warnings []string
	g.warn = func(msg string) { warnings = append(warnings, msg) }
	after, err := g.render()
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("diagnostics changed generation: %v", err)
	}
	want := []string{"Misplaced in Providers", "Controller.Service has tag \"injcet\"", "binding rule \"requried\"", "uri \"other\""}
	if len(warnings) != len(want) {
		t.Fatalf("unexpected diagnostics: %v", warnings)
	}
	for i, part := range want {
		if !strings.Contains(warnings[i], "main.go:") || !strings.Contains(warnings[i], part) {
			t.Errorf("want %s: %s", part, warnings[i])
		}
	}
}

func TestDynamicHints(t *testing.T) {
	dir := fixture(t)
	write(t, dir, "main.go", `package main
import (
 "context"
 app "github.com/1111mp/gin-app"
 "github.com/go-playground/validator/v10"
)
// @Controller /items
type Controller struct{}
type Input struct { ID string `+"\x60uri:\"tenant\" binding:\"emial\"\x60"+` }
// @GET /list
func (*Controller) Get(context.Context,Input)(string,error){return "",nil}
var Root=app.Module{Controllers:[]any{Controller{}}}
func main(){
 name,prefix:="emial","/:tenant"
 validator.New().RegisterAlias(name,"email")
 app.New(Root).SetGlobalPrefix(prefix)
}
`)
	g, err := Analyze(dir)
	if err != nil {
		t.Fatal(err)
	}
	g.warn = func(message string) { t.Error(message) }
	if _, err := g.render(); err != nil {
		t.Fatal(err)
	}
}
