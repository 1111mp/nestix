package users

import "github.com/1111mp/nestix"

// @Discover
var Module = nestix.Module{
	Exports: []any{nestix.Export[Lookup]()},
}
