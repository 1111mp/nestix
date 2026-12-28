package main

import (
	"context"
	"github.com/1111mp/nestix"
	"log"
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

var AppModule = nestix.Module{
	Controllers: []any{Controller{}},
}

func main() {
	app := nestix.New(AppModule)
	app.SetGlobalPrefix("/api")

	if err := app.Listen(":8080"); err != nil {
		log.Fatal(err)
	}
}
