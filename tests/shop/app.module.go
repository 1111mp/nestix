package main

import (
	"github.com/1111mp/gin-app"
	"shop.test/store/internal/orders"
	"shop.test/store/internal/users"
)

var AppModule = ginapp.Module{Imports: []ginapp.Module{users.Module, orders.Module}}
