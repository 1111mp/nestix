package main

import (
	"example.com/06-multi-module/internal/greetings"
	"github.com/1111mp/nestix"
)

var AppModule = nestix.Module{Imports: []nestix.Module{greetings.Module}}
