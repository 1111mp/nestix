package users

import "github.com/1111mp/gin-app"

var Module = ginapp.Module{
	Providers:   []any{NewService},
	Controllers: []any{NewController},
	Exports:     []any{ginapp.Export[Lookup]()},
}
