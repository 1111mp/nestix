package main

import (
	"context"
	"errors"
	"github.com/1111mp/nestix"
	"github.com/1111mp/nestix/route"
	"log"
)

var missing = errors.New("guest missing")

func mapError(err error) *route.Error {
	if errors.Is(err, missing) {
		return &route.Error{Status: 404, Code: "GUEST_NOT_FOUND"}
	}
	return nil
}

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

var AppModule = nestix.Module{
	Controllers: []any{Controller{}},
}

func main() {
	app := nestix.New(AppModule)
	app.SetGlobalPrefix("/api")
	app.SetErrorMapper(mapError)
	if err := app.Listen(":8080"); err != nil {
		log.Fatal(err)
	}
}
