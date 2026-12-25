package main

import (
	"example.com/05-module/internal/greetings"
	"github.com/1111mp/gin-app"
)

var AppModule = ginapp.Module{Imports: []ginapp.Module{greetings.Module}}
