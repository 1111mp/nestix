package orders

import (
	"context"
	"net/http"
	"slices"

	"github.com/1111mp/nestix"
	"github.com/1111mp/nestix/route"
	"shop.test/store/users"
)

// @Decorator Roles
var Roles = route.ListKey[string]("roles")

type Guard struct{}

func (*Guard) CanActivate(ctx context.Context, h http.Header) (context.Context, error) {
	ex, _ := route.ExecutionFrom(ctx)
	roles, ok := Roles.Get(ex.Reflector(), ex.Handler())
	if !ok || !slices.Contains(roles, h.Get("X-Role")) {
		return nil, &route.Error{Status: 403, Code: "DENIED"}
	}
	return ctx, nil
}

// @Controller /orders
type Controller struct {
	Users users.Lookup `inject:""`
}

// @GET /lookup
// @UseGuards Guard
// @Roles staff
func (c *Controller) Get(_ context.Context, in users.Input) (string, error) {
	return c.Users.Get(in.ID), nil
}

var Module = nestix.Module{
	Imports:     []nestix.Module{users.Module},
	Controllers: []any{Controller{}},
}
