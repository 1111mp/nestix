package main

import (
	"log"

	"github.com/1111mp/nestix"
)

func main() {
	app := nestix.New(AppModule)
	app.SetGlobalPrefix("/api")
	app.Use(mark)
	app.UseFor("GET", "/hello/:name", checkPreview)
	if err := app.Listen(":8080"); err != nil {
		log.Fatal(err)
	}
}
