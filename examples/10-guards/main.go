package main

import (
	"context"
	"github.com/1111mp/nestix"
	"github.com/1111mp/nestix/route"
	"log"
	"net/http"
)

type TokenGuard struct{}

func (*TokenGuard) CanActivate(ctx context.Context, h http.Header) (context.Context, error) {
	if len(h.Values("Authorization")) != 1 || h.Get("Authorization") != "Bearer demo" {
		return nil, &route.Error{Status: 401, Code: "UNAUTHORIZED"}
	}
	return ctx, nil
}

// @Controller /hello
type Controller struct{}
type Input struct {
	Name string `uri:"name" binding:"required"`
}

// @GET /:name
// @UseGuards TokenGuard
func (c *Controller) Hello(_ context.Context, in Input) (string, error) {
	return "Hello, " + in.Name + "!", nil
}

var AppModule = nestix.Module{
	Providers:   []any{TokenGuard{}},
	Controllers: []any{Controller{}},
}

func main() {
	app := nestix.New(AppModule)
	app.SetGlobalPrefix("/api")

	if err := app.Listen(":8080"); err != nil {
		log.Fatal(err)
	}
}
