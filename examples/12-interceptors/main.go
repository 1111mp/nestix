package main

import (
	"log"

	"github.com/1111mp/nestix"
)

func main() {
	app := nestix.New(AppModule)
	app.SetGlobalPrefix("/api")
	app.UseInterceptorsFor("GET", "/hello/:name", wrap)
	if err := app.Listen(":8080"); err != nil {
		log.Fatal(err)
	}
}
