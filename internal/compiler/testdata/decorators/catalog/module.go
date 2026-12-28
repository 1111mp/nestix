package catalog

import (
	"context"
	app "github.com/1111mp/nestix"
	_ "shop.test/store/orders"
	_ "shop.test/store/policy"
)

// @Controller /catalog
// @Public
// @Roles editor
type Catalog struct{}

// @GET /open
func (*Catalog) Open(context.Context, struct{}) (string, error) { return "open", nil }

// @GET /edit
// @Public false
func (*Catalog) Edit(context.Context, struct{}) (string, error) { return "edit", nil }

var Module = app.Module{Controllers: []any{Catalog{}}}
