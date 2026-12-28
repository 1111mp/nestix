package compiler

import (
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"
)

func TestExternalDynamicModule(t *testing.T) {
	dir := fixture(t)
	write(t, dir, "go.mod", readSource(t, filepath.Join(dir, "go.mod"))+"\nrequire example.test/redis v0.0.0\nreplace example.test/redis => ./redis\n")
	write(t, dir, "redis/go.mod", "module example.test/redis\ngo 1.26\n")
	write(t, dir, "redis/redis.go", `package redis
import app "github.com/1111mp/nestix"
type Options struct{Host string}
type Client struct{ Host string }
var Calls int
func connect(o Options)*Client{Calls++;return &Client{o.Host}}
func ForRoot(o Options) app.Module {
 return app.Module{Global:true, Providers:[]any{app.Value(o),connect},Exports:[]any{app.Export[*Client]()}}
}
func ForRootAsync[T any](factory func(T)(Options,error)) app.Module {
 return app.Module{Global:true, Providers:[]any{factory,connect},Exports:[]any{app.Export[*Client]()}}
}
`)
	for _, pkg := range []string{"users", "orders"} {
		write(t, dir, pkg+"/module.go", "package "+pkg+`
import (
 app "github.com/1111mp/nestix"
 "example.test/redis"
)
var Seen *redis.Client
func Observe(c *redis.Client) int {Seen=c;return 1}
var Module=app.Module{Providers:[]any{Observe}}
`)
	}
	const mainSrc = `package main
import (
 "errors"
 app "github.com/1111mp/nestix"
 cfg "github.com/1111mp/nestix/appconfig"
 "example.test/redis"
 "shop.test/store/users"
 "shop.test/store/orders"
)
type Settings struct{Host string ` + "`env:\"HOST\" default:\"from-config\"`" + `}
var failure=errors.New("cannot initialize")
var fail bool
var calls int
func options(c *Settings)(redis.Options,error){
 calls++
 if fail{return redis.Options{},failure}
 return redis.Options{Host:c.Host},nil
}
var Root=app.Module{Imports:[]app.Module{users.Module,REGISTER,orders.Module,cfg.ForRoot[Settings](cfg.WithoutEnvFile())}}
func main(){app.New(Root)}
`
	const probe = `package main
import (
 "errors"
 "net"
 "testing"
 app "github.com/1111mp/nestix"
 "example.test/redis"
 "shop.test/store/users"
 "shop.test/store/orders"
)
func TestClient(t *testing.T){
 start:=func(addr string)error{
  a:=app.New(Root)
  a.SetConfigLookup(func(string)(string,bool){return "",false})
  return a.Listen(addr)
 }
 const host="EXPECTED"
 if host=="from-config"{
  fail=true
  if err:=start("failure");!errors.Is(err,failure)||redis.Calls!=0||calls!=1{t.Fatalf("failure: %v calls=%d/%d",err,calls,redis.Calls)}
  fail=false
 }
 var previous *redis.Client
 for i:=1;i<=2;i++{
  var addr *net.AddrError
  if err:=start("success");!errors.As(err,&addr){t.Fatal(err)}
  if users.Seen==nil||users.Seen!=orders.Seen||users.Seen==previous||users.Seen.Host!=host||redis.Calls!=i{t.Fatalf("bad shared client: %v %v calls=%d",users.Seen,orders.Seen,redis.Calls)}
  previous=users.Seen
 }
 if host=="from-config"&&calls!=3{t.Fatalf("factory called %d times",calls)}
}
`
	for _, tc := range []struct{ name, reg, host string }{
		{"sync", `redis.ForRoot(redis.Options{Host:"explicit"})`, "explicit"},
		{"async", "redis.ForRootAsync(options)", "from-config"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			write(t, dir, "main.go", strings.Replace(mainSrc, "REGISTER", tc.reg, 1))
			write(t, dir, "main_test.go", strings.Replace(probe, "EXPECTED", tc.host, 1))
			checkListenAttempts(t, dir, 2)
		})
	}
}

func TestDynamicDiagnostics(t *testing.T) {
	dir := fixture(t)
	const head = `package main
import app "github.com/1111mp/nestix"
type A struct{}
type B struct{}
func NewA()*A{return nil}
func NewB(*A)*B{return nil}
func NeedB(*B)int{return 0}
var Local=app.Module{Providers:[]any{NewB}}
var Shared=app.Module{Global:true,Providers:[]any{NewA},Exports:[]any{app.Export[*A]()}}
func main(){app.New(Root)}
`
	const local = `func ForRoot()app.Module{return app.Module{Providers:[]any{NewA},Exports:[]any{app.Export[*A]()}}}
`
	cases := map[string]struct{ src, want string }{
		"nested": {local + `var Nested=app.Module{Imports:[]app.Module{ForRoot()}}
 var Root=app.Module{Imports:[]app.Module{Nested}}`, "ForRoot must appear directly in the root module Imports"},
		"register": {`func Register()app.Module{return app.Module{}}
 var Root=app.Module{Imports:[]app.Module{Register()}}`, "Register is unsupported"},
		"feature": {`func ForFeature()app.Module{return app.Module{}}
 var Nested=app.Module{Imports:[]app.Module{ForFeature()}}
 var Root=app.Module{Imports:[]app.Module{Nested}}`, "ForFeature is unsupported"},
		"twoInputs": {`func ForRootAsync[X,Y any](f func(X,Y)int)app.Module{return app.Module{Providers:[]any{f}}}
 func Use(*A,*B)int{return 1}
 var Both=app.Module{Global:true,Providers:[]any{NewA,NewB},Exports:[]any{app.Export[*A](),app.Export[*B]()}}
 var Root=app.Module{Imports:[]app.Module{ForRootAsync[*A,*B](Use),Both}}`, ""},
		"direct":    {local + `var Root=app.Module{Imports:[]app.Module{ForRoot()},Providers:[]any{NewB}}`, ""},
		"isolated":  {local + `var Root=app.Module{Imports:[]app.Module{ForRoot(),Local}}`, "missing provider"},
		"duplicate": {local + `var Root=app.Module{Imports:[]app.Module{ForRoot(),ForRoot()}}`, "duplicate root registration"},
		"global":    {`var Root=app.Module{Imports:[]app.Module{Local,Shared},Providers:[]any{NewB}}`, ""},
		"private": {`func ForRoot()app.Module{return app.Module{Global:true,Providers:[]any{NewA,NewB},Exports:[]any{app.Export[*B]()}}}
 var Root=app.Module{Imports:[]app.Module{ForRoot(),Local}}`, "missing provider"},
		"duplicateGlobal": {`var Other=app.Module{Global:true,Providers:[]any{NewA},Exports:[]any{app.Export[*A]()}}
 var Root=app.Module{Imports:[]app.Module{Shared,Other}}`, "duplicate global export"},
		"cycle": {`func MakeA(*B)*A{return nil}
 func ForRootAsync(f func(*B)*A)app.Module{return app.Module{Global:true,Providers:[]any{f},Exports:[]any{app.Export[*A]()}}}
 var Other=app.Module{Global:true,Providers:[]any{NewB},Exports:[]any{app.Export[*B]()}}
 var Root=app.Module{Imports:[]app.Module{ForRootAsync(MakeA),Other}}`, "dependency cycle"},
		"conditional": {`func ForRoot(b bool)app.Module{if b{return app.Module{}};return app.Module{}}
 var Root=app.Module{Imports:[]app.Module{ForRoot(true)}}`, "single return"},
		"nonconstant": {`var flag=true
 var Root=app.Module{Global:flag}`, "boolean constant"},
	}
	for name, tc := range cases {
		write(t, dir, name+"/main.go", head+tc.src)
	}
	roots, err := packages.Load(&packages.Config{Dir: dir, Mode: packages.LoadSyntax, BuildFlags: []string{"-mod=readonly"}}, "./...")
	if err != nil || len(roots) != len(cases) {
		t.Fatalf("load: %v", err)
	}
	for _, p := range roots {
		name := filepath.Base(p.PkgPath)
		want := cases[name].want
		_, err := analyze(p)
		if (want == "") != (err == nil) || err != nil && !strings.Contains(err.Error(), want) {
			t.Errorf("%s: want %q, got %v", name, want, err)
		}
	}
}

// A clean factory package still needs its function body during incremental
// analysis. A visibility change must invalidate consumers with no Go imports
// of the module that publishes the interface.
func TestDynamicSnapshot(t *testing.T) {
	dir := fixture(t)
	write(t, dir, "main.go", `package main
import (
 app "github.com/1111mp/nestix"
 "shop.test/store/logger"
 "shop.test/store/users"
)
var Root=app.Module{Imports:[]app.Module{logger.ForRoot(),users.Module}}
func main(){app.New(Root)}
`)
	write(t, dir, "api/api.go", `package api
type Logger interface{ Log() }
`)
	const source = `package logger
import (
 app "github.com/1111mp/nestix"
 "shop.test/store/api"
)
type log struct{}
func(*log)Log(){}
func newLog()*log{return &log{}}
func ForRoot()app.Module{
 return app.Module{Global:true,Providers:[]any{newLog},Exports:[]any{app.Export[api.Logger]()}}
}
`
	write(t, dir, "logger/module.go", source)
	write(t, dir, "users/module.go", `package users
import (
 app "github.com/1111mp/nestix"
 "shop.test/store/api"
)
func New(api.Logger)int{return 1}
var Module=app.Module{Providers:[]any{New}}
`)
	var s Snapshot
	if _, err := loadSnapshot(t.Context(), dir, &s); err != nil || s.Entry == "" {
		t.Fatalf("load: %v", err)
	}
	if _, err := s.reload(t.Context(), s.affected([]string{filepath.Join(dir, "users/module.go")})); err != nil {
		t.Fatal(err)
	}
	write(t, dir, "logger/module.go", strings.Replace(source, "Global:true", "Global:false", 1))
	if _, err := s.reload(t.Context(), s.affected([]string{filepath.Join(dir, "logger/module.go")})); err == nil || !strings.Contains(err.Error(), "missing provider") {
		t.Fatalf("stale global binding: %v", err)
	}
}
