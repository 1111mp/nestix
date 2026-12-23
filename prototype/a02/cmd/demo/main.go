package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/1111mp/gin-app/prototype/a02/internal/shop"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	dev := flag.Bool("dev", false, "report listener readiness to ginapp on fd 3")
	flag.Parse()
	addr := "127.0.0.1:8080"
	if *dev && os.Getenv("GINAPP_DEV_ADDR") != "" {
		addr = os.Getenv("GINAPP_DEV_ADDR")
	}
	app, err := shop.Build(addr, shop.Users(), shop.Catalog(), shop.Orders())
	if err != nil {
		log.Fatal(err)
	}
	if *dev {
		for _, line := range app.RouteList() {
			log.Print(line)
		}
		go func() {
			select {
			case bound := <-app.Listening():
				pipe := os.NewFile(3, "ready")
				fmt.Fprintln(pipe, bound)
				pipe.Close()
			case <-ctx.Done():
			}
		}()
	}
	if err := app.Run(ctx); err != nil {
		log.Fatal(err)
	}
}
