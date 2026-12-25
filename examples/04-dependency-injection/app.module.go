package main

import "github.com/1111mp/gin-app"

var AppModule = ginapp.Module{
	Providers:   []any{NewService},
	Controllers: []any{Controller{}},
}
