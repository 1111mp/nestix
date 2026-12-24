package main

import (
	"fmt"
	"os"
	"runtime/debug"

	"github.com/1111mp/gin-app/internal/cli"
)

func main() {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		fmt.Fprintln(os.Stderr, "ginapp: missing CLI build information")
		os.Exit(1)
	}
	if err := cli.Run(os.Args[1:], info.Main.Version); err != nil {
		fmt.Fprintln(os.Stderr, "ginapp:", err)
		os.Exit(1)
	}
}
