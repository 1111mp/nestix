package main

import "github.com/1111mp/nestix"

var AppModule = nestix.Module{
	Providers:   []any{NewSettings, NewService},
	Controllers: []any{Controller{}},
}
