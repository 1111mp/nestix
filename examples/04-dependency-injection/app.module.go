package main

import "github.com/1111mp/nestix"

var AppModule = nestix.Module{
	Providers:   []any{NewPrefix, NewService},
	Controllers: []any{Controller{}},
}
