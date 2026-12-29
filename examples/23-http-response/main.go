package main

import (
	"context"
	"log"

	"github.com/1111mp/nestix"
)

// @Controller /demo
type Controller struct{}

// @POST /check
// @HttpCode 201
// @Header X-Result created
func (*Controller) Check(context.Context, struct{}) (string, error) { return "created", nil }

var DemoModule = nestix.Module{Controllers: []any{Controller{}}}

func main() {
	if err := nestix.New(DemoModule).Listen(":8080"); err != nil {
		log.Fatal(err)
	}
}
