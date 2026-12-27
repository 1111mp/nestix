package gin

import (
	"fmt"
	"os"
	"runtime"
	"strings"

	"github.com/1111mp/nestix/internal/launch"
	"github.com/gin-gonic/gin"
)

// Gin's callbacks are process-wide, unsynchronized variables. Install once
// during package initialization, never swap hooks around Build or requests.
// Leave DebugPrintRouteFunc alone: Gin falls back to DebugPrintFunc for
// routes, and an application's route hook must always take precedence.
func init() {
	if launch.Supervised() && os.Getenv(gin.EnvGinMode) == "" && gin.IsDebugging() && gin.DebugPrintFunc == nil {
		gin.DebugPrintFunc = devDebug
	}
}

const modeWarning = `[WARNING] Running in "debug" mode. Switch to "release" mode in production.
 - using env:	export GIN_MODE=release
 - using code:	gin.SetMode(gin.ReleaseMode)

`

func devDebug(format string, args ...any) {
	switch format {
	case modeWarning:
		if ginCaller("BuildWithMapper") {
			return
		}
	case "%-6s %-25s --> %s (%d handlers)\n":
		if ginCaller("register") {
			return
		}
	case "redirecting request %d: %s --> %s":
		// Gin includes the raw path and query. The access record already
		// reports the redirect status without exposing either value.
		if ginCaller("(*development).ServeHTTP") {
			return
		}
	}
	// Mirror Gin v1.12 debugPrint, including late changes to DefaultWriter.
	if !strings.HasSuffix(format, "\n") {
		format += "\n"
	}
	fmt.Fprintf(gin.DefaultWriter, "[GIN-debug] "+format, args...)
}

// Gin passes no engine identity. Only suppress a known format when the
// immediate caller outside Gin is our adapter. Never search past application
// code (it might be serving a second engine inside a Nestix handler).
func ginCaller(want string) bool {
	var pcs [24]uintptr
	n := runtime.Callers(3, pcs[:]) // Callers, ginCaller, devDebug
	frames := runtime.CallersFrames(pcs[:n])
	for {
		frame, more := frames.Next()
		if !strings.HasPrefix(frame.Function, "github.com/gin-gonic/gin.") {
			return frame.Function == "github.com/1111mp/nestix/internal/adapter/gin."+want
		}
		if !more {
			return false
		}
	}
}
