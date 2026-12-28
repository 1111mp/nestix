package main

import "github.com/1111mp/nestix"

var AppModule = nestix.Module{
	Providers:   []any{Formatter{}, Service{}},
	Controllers: []any{Controller{}},
}
