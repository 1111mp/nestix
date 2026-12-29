package main

import (
	"context"
	"log"
	"strings"

	"github.com/1111mp/nestix"
	"github.com/1111mp/nestix/route"
)

type Input struct {
	Name string `json:"name" binding:"required"`
}
type Trim struct{}

func (*Trim) Transform(_ context.Context, v any, _ route.ArgumentMetadata) error {
	if in, ok := v.(*Input); ok {
		in.Name = strings.TrimSpace(in.Name)
	}
	return nil
}

// @Controller /demo
type Controller struct{}

// @POST /check
// @UsePipes Trim
func (*Controller) Check(_ context.Context, in Input) (string, error) { return in.Name, nil }

var DemoModule = nestix.Module{Controllers: []any{Controller{}}}

func main() {
	if err := nestix.New(DemoModule).Listen(":8080"); err != nil {
		log.Fatal(err)
	}
}
