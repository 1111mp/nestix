package main

import (
	"log"

	"github.com/1111mp/gin-app"
)

func main() {
	app := ginapp.New(AppModule)
	app.SetGlobalPrefix("/api")
	if err := app.Listen(":8080"); err != nil {
		log.Fatal(err)
	}
}
