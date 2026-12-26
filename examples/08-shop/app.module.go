package main

import (
	"github.com/1111mp/nestix"
	"shop.test/store/internal/orders"
	"shop.test/store/internal/users"
)

var AppModule = nestix.Module{Imports: []nestix.Module{users.Module, orders.Module}}
