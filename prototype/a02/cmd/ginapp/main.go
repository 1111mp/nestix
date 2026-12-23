package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/1111mp/gin-app/prototype/a02/generate"
)

func main() {
	args := os.Args[1:]
	if len(args) >= 1 && args[0] == "dev" && (len(args) == 1 || len(args) == 2 && args[1] == "--watch=poll") {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		err := dev(ctx, len(args) == 2)
		stop()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(args) < 2 || args[0] != "generate" || args[1] != "routes" || len(args) > 3 || len(args) == 3 && args[2] != "--check" {
		fmt.Fprintln(os.Stderr, "usage: ginapp dev [--watch=poll] | ginapp generate routes [--check]")
		os.Exit(2)
	}
	if err := generate.Run(".", len(args) == 3); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
