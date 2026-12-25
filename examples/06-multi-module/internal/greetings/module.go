package greetings

import (
	"example.com/06-multi-module/internal/names"
	"github.com/1111mp/gin-app"
)

// @Discover
var Module = ginapp.Module{Imports: []ginapp.Module{names.Module}}
