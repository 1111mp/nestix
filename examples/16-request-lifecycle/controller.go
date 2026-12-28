package main

import (
	"context"
	"log"
)

// @Controller /hello
type Controller struct{}
type Input struct {
	Name string `uri:"name" binding:"required,min=2"`
}

// @GET /:name
// @UseGuards TokenGuard
func (c *Controller) Hello(_ context.Context, in Input) (string, error) {
	log.Print("controller")
	return "Hello, " + in.Name + "!", nil
}
