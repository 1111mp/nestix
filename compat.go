package ginapp

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime/debug"

	"github.com/1111mp/gin-app/internal/launch"
)

func handoff() error {
	if launch.Forwarded() {
		return errors.New("missing generated module assembly after ginapp handoff; refusing to restart")
	}
	path, err := exec.LookPath("ginapp")
	if err != nil {
		version := "<cliVersion>"
		if info, ok := debug.ReadBuildInfo(); ok {
			for _, dep := range info.Deps {
				if dep.Path == launch.Framework {
					if dep.Replace != nil {
						dep = dep.Replace
					}
					if dep.Version != "" {
						version = dep.Version
					}
					break
				}
			}
		}
		return fmt.Errorf("missing generated module assembly: %w; install with go install %s/cmd/ginapp@%s", err, launch.Framework, version)
	}
	return launch.Exec(path, append([]string{launch.Command}, os.Args[1:]...), append(os.Environ(), launch.Marker+"=1"))
}
