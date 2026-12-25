package users

import (
	"context"
	"errors"

	"github.com/1111mp/gin-app/route"
)

// @Controller /users
type Controller struct {
	Service *Service `inject:""`
}

type getInput struct {
	ID string `uri:"id" binding:"required"`
}

// @GET /:id
func (c *Controller) Get(ctx context.Context, in getInput) (User, error) {
	u, err := c.Service.Get(ctx, in.ID)
	if errors.Is(err, ErrNotFound) {
		return User{}, &route.Error{Status: 404, Code: "USER_NOT_FOUND"}
	}
	return u, err
}
