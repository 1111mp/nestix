package main

import (
	"context"
)

// @Controller /hello
type Controller struct {
	Greeting *Greeting `inject:""`
}
type Input struct {
	Name string `uri:"name" binding:"required"`
}

// @GET /:name
func (c *Controller) Hello(_ context.Context, in Input) (string, error) {
	return c.Greeting.Prefix + ", " + in.Name + "!", nil
}
