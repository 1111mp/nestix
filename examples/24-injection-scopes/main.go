package main

import (
	"context"
	"log"

	"github.com/1111mp/nestix"
	"github.com/1111mp/nestix/route"
)

type Info struct{ ID string }

func NewInfo(ctx context.Context) *Info {
	ex, _ := route.ExecutionFrom(ctx)
	return &Info{ID: ex.Request().Header.Get("X-ID")}
}

type Counter struct{ Count int }
type Left struct {
	Info    *Info    `inject:""`
	Counter *Counter `inject:""`
}
type Right struct {
	Info    *Info    `inject:""`
	Counter *Counter `inject:""`
}

// @Controller /demo
type Controller struct {
	Left  *Left  `inject:""`
	Right *Right `inject:""`
}

// @GET /check
func (c *Controller) Check(context.Context, struct{}) (string, error) {
	if c.Left.Info != c.Right.Info || c.Left.Counter == c.Right.Counter {
		return "", &route.Error{Status: 500, Code: "WRONG_SCOPE"}
	}
	return c.Left.Info.ID, nil
}

var DemoModule = nestix.Module{Providers: []any{nestix.RequestScoped(NewInfo), nestix.Transient(Counter{}), Left{}, Right{}}, Controllers: []any{Controller{}}}

func main() {
	if err := nestix.New(DemoModule).Listen(":8080"); err != nil {
		log.Fatal(err)
	}
}
