//go:build ignore

// Forward the real Go command and record only dev validation builds.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

func main() {
	cmd := exec.Command(os.Getenv("P1_GO"), os.Args[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	start := time.Now()
	if err := cmd.Run(); err != nil {
		if cmd.ProcessState == nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(cmd.ProcessState.ExitCode())
	}
	if len(os.Args) > 1 && os.Args[1] == "build" && strings.Contains(strings.Join(os.Args, " "), "-overlay=") {
		elapsed := time.Since(start).Milliseconds()
		if err := os.WriteFile(os.Getenv("P1_TIME"), []byte(fmt.Sprint(elapsed)), 0600); err != nil {
			panic(err)
		}
	}
}
