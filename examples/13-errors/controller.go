package main

import (
	"context"
)

// @Controller /hello
type Controller struct{}
type Input struct {
	Name string `uri:"name" binding:"required"`
}

// @GET /:name
func (c *Controller) Hello(_ context.Context, in Input) (string, error) {
	if in.Name == "unknown" {
		return "", missing
	}
	return "Hello, " + in.Name + "!", nil
}
