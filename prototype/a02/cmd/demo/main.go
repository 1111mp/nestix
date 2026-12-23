package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/1111mp/gin-app/prototype/a02/internal/shop"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	app, err := shop.Build("127.0.0.1:8080", shop.Users(), shop.Catalog(), shop.Orders())
	if err != nil {
		log.Fatal(err)
	}
	if err := app.Run(ctx); err != nil {
		log.Fatal(err)
	}
}
