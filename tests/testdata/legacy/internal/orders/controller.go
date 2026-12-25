package orders

import (
	"context"

	"shop.test/store/internal/users"
)

// @Controller /orders
type Controller struct{ svc users.Lookup }

func NewController(s users.Lookup) *Controller { return &Controller{svc: s} }

type getInput struct {
	ID string `uri:"id" binding:"required"`
}

// @GET /:id
func (c *Controller) Get(ctx context.Context, in getInput) (users.User, error) {
	return c.svc.Get(ctx, in.ID)
}
