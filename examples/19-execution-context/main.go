package main

import (
	"context"
	"log"

	"github.com/1111mp/nestix"
	"github.com/1111mp/nestix/route"
)

// @Controller /demo
type Controller struct{}

// @GET /check
func (*Controller) Check(ctx context.Context, _ struct{}) (string, error) {
	ex, ok := route.ExecutionFrom(ctx)
	if !ok {
		return "", &route.Error{Status: 500, Code: "NO_CONTEXT"}
	}
	return ex.Request().Header.Get("X-Trace"), nil
}

var DemoModule = nestix.Module{Controllers: []any{Controller{}}}

func main() {
	if err := nestix.New(DemoModule).Listen(":8080"); err != nil {
		log.Fatal(err)
	}
}
