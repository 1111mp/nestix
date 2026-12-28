package main

import (
	app "github.com/1111mp/nestix"
	"shop.test/store/catalog"
	"shop.test/store/orders"
)

var Root = app.Module{Imports: []app.Module{orders.Module, catalog.Module}}

func main() { app.New(Root) }
