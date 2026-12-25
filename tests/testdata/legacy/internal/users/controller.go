package users

import (
	"context"
	"errors"

	"github.com/1111mp/gin-app/route"
)

// @Controller /users
type Controller struct{ svc *service }

func NewController(s *service) *Controller { return &Controller{svc: s} }

type getInput struct {
	ID string `uri:"id" binding:"required"`
}

// @GET /:id
func (c *Controller) Get(ctx context.Context, in getInput) (User, error) {
	u, err := c.svc.Get(ctx, in.ID)
	if errors.Is(err, ErrNotFound) {
		return User{}, &route.Error{Status: 404, Code: "USER_NOT_FOUND"}
	}
	return u, err
}
