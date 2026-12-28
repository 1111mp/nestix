package main

import (
	app "github.com/1111mp/nestix"
	"github.com/1111mp/nestix/route"
	"shop.test/store/orders"
	"shop.test/store/policy"
)

func rootInterceptor() route.Interceptor { return orders.Label("root").Intercept }

var Root = app.Module{
	Providers: []any{app.GlobalInterceptor(rootInterceptor)},
	Imports:   []app.Module{orders.Module, policy.ForRoot(policy.Options{Label: "dynamic"})},
}

func main() { app.New(Root) }
