package main

import (
	"context"
	"log"

	"github.com/1111mp/nestix"
	"github.com/1111mp/nestix/route"
)

var Audience = route.ScalarKey[string]("audience")

func Policy() (*route.Reflector, error) {
	c := route.Controller[Controller]()
	return route.NewReflector(Audience.On(c, "team"), Audience.On(c.Handler("Check"), "owner"))
}

// @Controller /demo
type Controller struct {
	Policy *route.Reflector `inject:""`
}

// @GET /check
func (c *Controller) Check(ctx context.Context, _ struct{}) (string, error) {
	ex, ok := route.ExecutionFrom(ctx)
	if !ok || !ex.HasHandler() {
		return "", &route.Error{Status: 500, Code: "NO_HANDLER"}
	}
	value, _ := Audience.GetAllAndOverride(c.Policy, ex.Handler(), ex.Controller())
	return value, nil
}

var DemoModule = nestix.Module{Providers: []any{Policy}, Controllers: []any{Controller{}}}

func main() {
	if err := nestix.New(DemoModule).Listen(":8080"); err != nil {
		log.Fatal(err)
	}
}
