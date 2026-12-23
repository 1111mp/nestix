package users

import (
	"context"
	"errors"

	"github.com/1111mp/gin-app/prototype/a02/route"
)

type reader interface {
	Lookup
	Get(context.Context, string) (User, error)
	List(context.Context, int) ([]User, error)
}

// @Controller /users
type Controller struct{ svc reader }
type getInput struct {
	ID string `uri:"id" binding:"required"`
}

// @GET /:id
func (c *Controller) Get(ctx context.Context, in getInput) (User, error) {
	user, err := c.svc.Get(ctx, in.ID)
	if errors.Is(err, ErrNotFound) {
		return User{}, &route.Error{Status: 404, Code: "USER_NOT_FOUND"}
	}
	return user, err
}

type listInput struct {
	Limit int `form:"limit" binding:"omitempty,min=1,max=100"`
}

// @GET /
func (c *Controller) List(ctx context.Context, in listInput) ([]User, error) {
	if in.Limit == 0 {
		in.Limit = 20
	}
	return c.svc.List(ctx, in.Limit)
}
