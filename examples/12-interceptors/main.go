package main

import (
	"context"
	"github.com/1111mp/nestix"
	"github.com/1111mp/nestix/route"
	"log"
)

func wrap(ctx context.Context, next route.Next) (any, error) {
	value, err := next()
	if err != nil {
		return nil, err
	}
	return map[string]any{"data": value}, nil
}

// @Controller /hello
type Controller struct{}
type Input struct {
	Name string `uri:"name" binding:"required"`
}

// @GET /:name
func (c *Controller) Hello(_ context.Context, in Input) (string, error) {
	return "Hello, " + in.Name + "!", nil
}

var AppModule = nestix.Module{
	Controllers: []any{Controller{}},
}

func main() {
	app := nestix.New(AppModule)
	app.SetGlobalPrefix("/api")
	app.UseInterceptorsFor("GET", "/hello/:name", wrap)
	if err := app.Listen(":8080"); err != nil {
		log.Fatal(err)
	}
}
