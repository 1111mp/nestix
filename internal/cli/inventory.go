package cli

import (
	"fmt"
	"net"
	"slices"
	"time"

	"github.com/1111mp/nestix/internal/compiler"
	"github.com/fatih/color"
)

type inventory struct{ modules, routes []string }

func describe(live *child, display compiler.Display) inventory {
	result := inventory{modules: display.Modules}
	for key, line := range live.routes {
		if name := display.Handlers[key]; name != "" {
			line += " → " + name
		}
		result.routes = append(result.routes, line)
	}
	slices.Sort(result.routes)
	return result
}

func address(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err == nil && net.ParseIP(host).IsUnspecified() {
		return "http://localhost:" + port + " (bound " + addr + ")"
	}
	return "http://" + addr
}

func count(n int, unit string) string {
	if n != 1 {
		unit += "s"
	}
	return fmt.Sprintf("%d %s", n, unit)
}

func (i inventory) ready(last *inventory, addr string, recovering bool, elapsed time.Duration) {
	modulesChanged := last == nil || !slices.Equal(last.modules, i.modules)
	routesChanged := last == nil || !slices.Equal(last.routes, i.routes)
	if modulesChanged {
		for _, name := range i.modules {
			status(color.FgMagenta, "Modules", "%s", name)
		}
	}
	if routesChanged {
		for _, line := range i.routes {
			status(color.FgBlue, "Routes", "%s", line)
		}
		if len(i.routes) == 0 {
			status(color.FgBlue, "Routes", "0 routes · Create your first module: nestix g module users")
		}
	}
	state := ""
	if recovering {
		state = "Recovered "
	} else if last != nil {
		state = "Restarted "
	}
	detail := ""
	if modulesChanged || routesChanged {
		detail = count(len(i.modules), "module") + " · " + count(len(i.routes), "route") + " · "
	}
	status(color.FgGreen, "Ready", "%s%s · %s%s", state, address(addr), detail, elapsed.Round(time.Millisecond))
}
