package users

import "github.com/1111mp/nestix"

var Module = nestix.Module{
	Providers:   []any{NewService},
	Controllers: []any{NewController},
	Exports:     []any{nestix.Export[Lookup]()},
}
