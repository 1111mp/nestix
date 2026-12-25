package greetings

import (
	"context"
	"example.com/06-multi-module/internal/names"
)

// @Controller /hello
type Controller struct {
	Names names.Formatter `inject:""`
}
type input struct {
	Name string `uri:"name" binding:"required"`
}

// @GET /:name
func (c *Controller) Hello(_ context.Context, in input) (string, error) {
	return "Hello, " + c.Names.Format(in.Name) + "!", nil
}
