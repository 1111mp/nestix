package greetings

import (
	"example.com/06-multi-module/internal/names"
	"github.com/1111mp/nestix"
)

// @Discover
var Module = nestix.Module{Imports: []nestix.Module{names.Module}}
