package main

import (
	app "github.com/1111mp/nestix"
	"shop.test/store/orders"
)

var Root = app.Module{Imports: []app.Module{orders.Module}}

func main() { app.New(Root) }
