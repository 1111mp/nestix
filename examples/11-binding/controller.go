package main

import (
	"context"
)

// @Controller /hello
type Controller struct{}
type Input struct {
	Name string `json:"name" binding:"required,min=2"`
}

// @POST /preview
func (c *Controller) Hello(_ context.Context, in Input) (string, error) {
	return "Hello, " + in.Name + "!", nil
}
