package main

import (
	"github.com/1111mp/gin-app"
)

// @Discover
var AppModule = ginapp.Module{Providers: []any{NewService}}
