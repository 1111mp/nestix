package main

import (
	"context"
	"errors"
	"github.com/1111mp/nestix"
	"log"
	"os"
)

type Greeting struct{ Prefix string }

func NewGreeting() (*Greeting, error) {
	lang := os.Getenv("HELLO_LANGUAGE")
	switch lang {
	case "", "en":
		return &Greeting{Prefix: "Hello"}, nil
	case "fr":
		return &Greeting{Prefix: "Bonjour"}, nil
	default:
		return nil, errors.New("HELLO_LANGUAGE must be en or fr")
	}
}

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

var AppModule = nestix.Module{
	Providers:   []any{NewGreeting},
	Controllers: []any{Controller{}},
}

func main() {
	app := nestix.New(AppModule)
	app.SetGlobalPrefix("/api")

	if err := app.Listen(":8080"); err != nil {
		log.Fatal(err)
	}
}
