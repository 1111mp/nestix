package main

import "github.com/1111mp/gin-app"

var AppModule = ginapp.Module{
	Controllers: []any{Controller{}},
}
