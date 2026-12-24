// Package launch defines the private launcher protocol shared with the CLI.
package launch

import "os"

const (
	Framework = "github.com/1111mp/gin-app"
	Command   = "__run"
	Marker    = "GINAPP_HANDOFF"
)

func Forwarded() bool { return os.Getenv(Marker) != "" }

// ReadyMarker identifies the CLI's inherited one-shot readiness pipe (fd 3).
const ReadyMarker = "GINAPP_DEV_READY"

func NotifyListening(addr string) {
	if os.Getenv(ReadyMarker) != "1" {
		return
	}
	os.Unsetenv(ReadyMarker)
	if w := os.NewFile(3, "ginapp-ready"); w != nil {
		defer w.Close()
		_, _ = w.WriteString(addr + "\n")
	}
}
