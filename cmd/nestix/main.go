package main

import (
	"errors"
	"os"
	"runtime/debug"

	"github.com/1111mp/nestix/internal/cli"
)

func main() {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		cli.PrintError(errors.New("missing CLI build information"))
		os.Exit(1)
	}
	if err := cli.Run(os.Args[1:], info.Main.Version); err != nil {
		cli.PrintError(err)
		os.Exit(1)
	}
}
