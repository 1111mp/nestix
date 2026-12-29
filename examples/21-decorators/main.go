package main

import (
	"context"
	"log"

	"github.com/1111mp/nestix"
	"github.com/1111mp/nestix/route"
)

// @Decorator Featured
var FeaturedKey = route.ScalarKey[bool]("featured")

// @Controller /demo
type Controller struct{}

// @GET /check
// @Featured
func (*Controller) Check(ctx context.Context, _ struct{}) (bool, error) {
	ex, ok := route.ExecutionFrom(ctx)
	if !ok || !ex.HasHandler() || ex.Reflector() == nil {
		return false, &route.Error{Status: 500, Code: "NO_POLICY"}
	}
	v, _ := FeaturedKey.GetAllAndOverride(ex.Reflector(), ex.Handler(), ex.Controller())
	return v, nil
}

var DemoModule = nestix.Module{Controllers: []any{Controller{}}}

func main() {
	if err := nestix.New(DemoModule).Listen(":8080"); err != nil {
		log.Fatal(err)
	}
}
