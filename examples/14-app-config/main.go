package main

import (
	"context"
	"github.com/1111mp/nestix"
	"github.com/1111mp/nestix/appconfig"
	"log"
)

type Settings struct {
	Prefix string `env:"HELLO_PREFIX" default:"Hello" validate:"required"`
}

func NewSettings(lookup appconfig.Lookup) (*Settings, error) {
	return appconfig.Load[Settings](lookup)
}

// @Controller /hello
type Controller struct {
	Settings *Settings `inject:""`
}
type Input struct {
	Name string `uri:"name" binding:"required"`
}

// @GET /:name
func (c *Controller) Hello(_ context.Context, in Input) (string, error) {
	return c.Settings.Prefix + ", " + in.Name + "!", nil
}

var AppModule = nestix.Module{
	Providers:   []any{NewSettings},
	Controllers: []any{Controller{}},
}

func main() {
	app := nestix.New(AppModule)
	app.SetGlobalPrefix("/api")

	if err := app.Listen(":8080"); err != nil {
		log.Fatal(err)
	}
}
