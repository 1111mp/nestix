package users

import "context"

// @Controller /users
type Controller struct{ svc *service }

func NewController(s *service) *Controller { return &Controller{svc: s} }

type getInput struct {
	ID string `uri:"id" binding:"required"`
}

// @GET /:id
func (c *Controller) Get(ctx context.Context, in getInput) (User, error) {
	return c.svc.Get(ctx, in.ID)
}
