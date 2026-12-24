// Command go traces application builds during the native dev smoke test.
// Use an executable on all platforms: Windows exec.Command cannot run a shell script.
package main

import (
	"encoding/json"
	"log"
	"os"
	"os/exec"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "build" {
		f, err := os.OpenFile(os.Getenv("BUILD_TRACE"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
		if err != nil {
			log.Fatal(err)
		}
		if err := json.NewEncoder(f).Encode(os.Args[1:]); err != nil {
			log.Fatal(err)
		}
		if err := f.Close(); err != nil {
			log.Fatal(err)
		}
	}
	cmd := exec.Command(os.Getenv("REAL_GO"), os.Args[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		if e, ok := err.(*exec.ExitError); ok {
			os.Exit(e.ExitCode())
		}
		log.Fatal(err)
	}
}
