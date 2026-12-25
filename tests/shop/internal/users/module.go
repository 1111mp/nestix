package users

import "github.com/1111mp/gin-app"

// @Discover
var Module = ginapp.Module{
	Exports: []any{ginapp.Export[Lookup]()},
}
