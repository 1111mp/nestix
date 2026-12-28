package orders

import (
	"context"
	"example.com/14-app-config/settings"
	"github.com/1111mp/nestix"
)

var Module = nestix.Module{
	Providers:   []any{Service{}},
	Controllers: []any{Controller{}},
}

type Service struct {
	Config *settings.Config `inject:""`
}

func (s *Service) Greet(name string) string {
	return s.Config.Greeting.Prefix + ", " + name + "! (orders)"
}

// @Controller /orders
type Controller struct {
	Service *Service `inject:""`
}

type Input struct {
	Name string `uri:"name" binding:"required"`
}

// @GET /:name
func (c *Controller) Hello(_ context.Context, in Input) (string, error) {
	return c.Service.Greet(in.Name), nil
}
