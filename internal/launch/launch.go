// Package launch defines the private launcher protocol shared with the CLI.
package launch

import "os"

const (
	Framework = "github.com/1111mp/gin-app"
	Command   = "__run"
	Marker    = "GINAPP_HANDOFF"
)

func Forwarded() bool { return os.Getenv(Marker) != "" }

// ReadyMarker identifies the dev supervisor's control socket (fd 3).
const ReadyMarker = "GINAPP_DEV_READY"
