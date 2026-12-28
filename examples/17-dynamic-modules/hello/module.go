package hello

import (
	"context"
	"example.com/17-dynamic-modules/greeting"

	"github.com/1111mp/nestix"
)

var Module = nestix.Module{Controllers: []any{Controller{}}}

// @Controller /hello
type Controller struct {
	Client *greeting.Client `inject:""`
}

type Input struct {
	Name string `uri:"name" binding:"required"`
}

// @GET /:name
func (c *Controller) Hello(_ context.Context, in Input) (string, error) {
	return c.Client.Hello(in.Name), nil
}
