package compiler

import (
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"
)

func TestRootConfigApps(t *testing.T) {
	dir := fixture(t)
	write(t, dir, "settings/config.go", `package settings
type Config struct {
 DB struct { Host string `+"`env:\"SECRET_HOST\" validate:\"required\"`"+` }
}
`)
	write(t, dir, "users/module.go", `package users
import (
 app "github.com/1111mp/nestix"
 "shop.test/store/settings"
)
type Service struct { Config *settings.Config `+"`inject:\"\"`"+` }
var Seen = make(chan *settings.Config,2)
func Observe(s *Service) int { Seen<-s.Config; return 1 }
var Module=app.Module{Providers:[]any{Service{},Observe}}
`)
	write(t, dir, "orders/module.go", `package orders
import (
 app "github.com/1111mp/nestix"
 "shop.test/store/settings"
)
var Seen = make(chan *settings.Config,2)
func New(c *settings.Config) int { Seen<-c; return 1 }
var Module=app.Module{Providers:[]any{New}}
`)
	const mainSrc = `package main
import (
 app "github.com/1111mp/nestix"
 cfg "github.com/1111mp/nestix/appconfig"
 "shop.test/store/settings"
 "shop.test/store/users"
 "shop.test/store/orders"
)
var Root=app.Module{Imports:[]app.Module{users.Module,cfg.ForRoot[settings.Config](cfg.WithEnvFile("app.env")),orders.Module}}
func main(){app.New(Root)}
`
	write(t, dir, "main.go", mainSrc)
	write(t, dir, "app.env", "SECRET_HOST=file")
	write(t, dir, "main_test.go", `package main
import (
 "errors"
 "net"
 "sync"
 "testing"
 app "github.com/1111mp/nestix"
 "shop.test/store/settings"
 "shop.test/store/users"
 "shop.test/store/orders"
)
func TestParallel(t *testing.T){
 var wg sync.WaitGroup
 for _,host:=range []string{"custom","file"}{
 wg.Go(func(){
 a:=app.New(Root)
 calls:=0
 a.SetConfigLookup(func(key string)(string,bool){calls++;return host,host=="custom"})
 var addr *net.AddrError
 if err:=a.Listen("success");!errors.As(err,&addr)||calls!=1{t.Errorf("startup: %v calls %d",err,calls)}
 })
 }
 wg.Wait()
 if len(users.Seen)!=2 || len(orders.Seen)!=2{t.Fatal("missing providers")}
 seen:=map[string]*settings.Config{}
 for range 2 {c:=<-users.Seen;seen[c.DB.Host]=c}
 if seen["custom"]==nil||seen["file"]==nil||seen["custom"]==seen["file"]{t.Fatal("apps not isolated")}
 for range 2 {c:=<-orders.Seen;if seen[c.DB.Host]!=c{t.Fatal("not shared")};delete(seen,c.DB.Host)}
}
`)
	checkListenAttempts(t, dir, 2)
	var s Snapshot
	g, err := loadSnapshot(t.Context(), dir, &s)
	if err != nil || s.Entry == "" {
		t.Fatalf("snapshot: %v", err)
	}
	if _, err = g.render(); err != nil {
		t.Fatal(err)
	}
	write(t, dir, "main.go", strings.Replace(mainSrc, "settings.Config]", "Other]", 1)+"\ntype Other struct{V settings.Config}\n")
	_, err = s.reload(t.Context(), s.affected([]string{filepath.Join(dir, "main.go")}))
	if err == nil || !strings.Contains(err.Error(), "missing provider") {
		t.Fatalf("stale config after type change: %v", err)
	}
}

func TestRootConfigUnused(t *testing.T) {
	dir := fixture(t)
	write(t, dir, "main.go", `package main
import (
 app "github.com/1111mp/nestix"
 "github.com/1111mp/nestix/appconfig"
)
type Settings struct{ Token string `+"`env:\"SECRET\" validate:\"required\"`"+` }
var Root=app.Module{Imports:[]app.Module{appconfig.ForRoot[Settings]()}}
func main(){app.New(Root)}
`)
	write(t, dir, "main_test.go", `package main
import (
 "os"
 "testing"
 app "github.com/1111mp/nestix"
)
func TestUnused(t *testing.T){
 for _,tc:=range []struct{data,want string}{
 {"SECRET=","config Token: required"},
 {"SECRET=\"private","config: invalid environment file"},
 }{
 if err:=os.WriteFile(".env",[]byte(tc.data),0600);err!=nil{t.Fatal(err)}
 a:=app.New(Root)
 a.SetConfigLookup(func(string)(string,bool){return "",false})
 if err:=a.Listen("failure");err==nil||err.Error()!=tc.want{t.Fatalf("unsafe diagnostic: %v",err)}
 }
}
`)
	checkListenAttempts(t, dir, 0)
}

func TestRootConfigDiagnostics(t *testing.T) {
	dir := fixture(t)
	const head = `package main
import (
 app "github.com/1111mp/nestix"
 c "github.com/1111mp/nestix/appconfig"
)
type Config struct{}
func (*Config) Read(){}
func main(){app.New(Root)}
`
	cases := map[string]struct{ src, want string }{
		"indirect": {`var ConfigModule=c.ForRoot[Config]()
 var Root=app.Module{Imports:[]app.Module{ConfigModule}}`, "root module Imports"},
		"duplicate": {`var Root=app.Module{Imports:[]app.Module{c.ForRoot[Config](),c.ForRoot[Config]()}}`, "duplicate appconfig.ForRoot"},
		"child": {`var Child=app.Module{Imports:[]app.Module{c.ForRoot[Config]()}}
 var Root=app.Module{Imports:[]app.Module{Child}}`, "root module Imports"},
		"provider": {`var Root=app.Module{Providers:[]any{c.ForRoot[Config]()}}`, "root module Imports"},
		"pointer":  {`var Root=app.Module{Imports:[]app.Module{c.ForRoot[*Config]()}}`, "named struct"},
		"conflict": {`var Child=app.Module{Providers:[]any{Config{}}}
 var Root=app.Module{Imports:[]app.Module{Child,c.ForRoot[Config]()}}`, "conflicts with appconfig.ForRoot"},
		"interfaceview": {`func Use(interface{Read()})int{return 0}
 var Root=app.Module{Imports:[]app.Module{c.ForRoot[Config]()},Providers:[]any{Use}}`, "missing provider"},
		"private": {`type Private struct{}
 func Use(*Private)int{return 0}
 var Child=app.Module{Providers:[]any{Use}}
 var Root=app.Module{Imports:[]app.Module{Child,c.ForRoot[Config]()},Providers:[]any{Private{}}}`, "missing provider"},
	}
	for name, tc := range cases {
		write(t, dir, name+"/main.go", head+tc.src)
	}
	roots, err := packages.Load(&packages.Config{Dir: dir, Mode: packages.LoadSyntax, BuildFlags: []string{"-mod=readonly"}}, "./...")
	if err != nil || len(roots) != len(cases) {
		t.Fatalf("load: %v", err)
	}
	for _, p := range roots {
		want := cases[filepath.Base(p.PkgPath)].want
		if _, err := analyze(p); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: want %s, got %v", p.PkgPath, want, err)
		}
	}
}
