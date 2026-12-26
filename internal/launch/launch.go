// Package launch defines the private launcher protocol shared with the CLI.
package launch

import "os"

const (
	Framework = "github.com/1111mp/nestix"
	Command   = "__run"
	Marker    = "NESTIX_HANDOFF"
)

func Forwarded() bool { return os.Getenv(Marker) != "" }

// ReadyMarker identifies the dev supervisor's control channel.
const ReadyMarker = "NESTIX_DEV_READY"
