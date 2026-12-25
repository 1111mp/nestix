package orders

import (
	"context"

	"shop.test/store/internal/users"
)

// @Controller /orders
type Controller struct {
	Users users.Lookup `inject:""`
}

type getInput struct {
	ID string `uri:"id" binding:"required"`
}

// @GET /:id
func (c *Controller) Get(ctx context.Context, in getInput) (users.User, error) {
	return c.Users.Get(ctx, in.ID)
}
