package main

import (
	"context"
	"log"

	"github.com/1111mp/nestix"
	"github.com/1111mp/nestix/route"
)

func main() {
	app := nestix.New(AppModule)
	app.UseGlobalFilters(route.Catch[route.PanicError](func(context.Context, route.PanicError) *route.Error {
		return &route.Error{Status: 500, Code: "REQUEST_FAILED"}
	}))
	if err := app.Listen(":8080"); err != nil {
		log.Fatal(err)
	}
}
