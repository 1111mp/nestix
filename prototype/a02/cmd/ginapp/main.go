package main

import (
	"fmt"
	"github.com/1111mp/gin-app/prototype/a02/generate"
	"os"
)

func main() {
	args := os.Args[1:]
	if len(args) < 2 || args[0] != "generate" || args[1] != "routes" || len(args) > 3 || len(args) == 3 && args[2] != "--check" {
		fmt.Fprintln(os.Stderr, "usage: ginapp generate routes [--check]")
		os.Exit(2)
	}
	if err := generate.Run(".", len(args) == 3); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
