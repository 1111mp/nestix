package main

import (
	"fmt"
	"os"
	"runtime/debug"

	"github.com/1111mp/nestix/internal/cli"
)

func main() {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		fmt.Fprintln(os.Stderr, "nestix: missing CLI build information")
		os.Exit(1)
	}
	if err := cli.Run(os.Args[1:], info.Main.Version); err != nil {
		fmt.Fprintln(os.Stderr, "nestix:", err)
		os.Exit(1)
	}
}
