// Package ginapp declares application modules and runs the HTTP application.
package ginapp

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"reflect"
	"sync/atomic"
	"syscall"

	"github.com/1111mp/gin-app/internal/adapter/gin"
	"github.com/1111mp/gin-app/internal/launch"
	"github.com/1111mp/gin-app/internal/runtime"
	"github.com/1111mp/gin-app/route"
)

// Module describes a package-level declaration consumed by the generator.
type Module struct {
	Imports     []Module
	Providers   []any
	Controllers []any
	Exports     []any
}

// Export declares an interface visible to directly importing modules.
func Export[T any]() any { return reflect.TypeFor[T]() }

// NodeV1 and InstallV1 are reserved for the generated main package.
type NodeV1 = runtime.Node

var assembly []NodeV1

// InstallV1 installs the single entry graph at init time. Only declarations
// are shared. Every application constructs its own instances and handlers.
func InstallV1(nodes []NodeV1) {
	if assembly != nil {
		panic("ginapp: duplicate generated assembly")
	}
	assembly = nodes
}

// App is a single application instance. Configure it before calling Listen.
type App struct {
	root   Module
	prefix string
	used   atomic.Bool
}

// New records the root declaration without running constructors or opening sockets.
func New(root Module) *App { return &App{root: root} }

// SetGlobalPrefix sets the common path prefix for all controllers.
func (a *App) SetGlobalPrefix(prefix string) { a.prefix = prefix }

// Listen serves until an interrupt, SIGTERM or a server error.
func (a *App) Listen(addr string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	launch.WatchParent(stop)
	return a.run(ctx, addr)
}

func (a *App) run(ctx context.Context, addr string) error {
	if !a.used.CompareAndSwap(false, true) {
		return errors.New("ginapp: application already run")
	}

	m := a.root
	if assembly == nil {
		// Keep standalone empty applications usable outside a CLI project.
		_, err := os.Stat("ginapp.yaml")
		if launch.Forwarded() || !errors.Is(err, os.ErrNotExist) || len(m.Imports)+len(m.Providers)+len(m.Controllers)+len(m.Exports) != 0 {
			return handoff()
		}
	}
	var routes []route.Route
	options, err := runtime.Assembly(assembly, &routes)
	if err != nil {
		return err
	}
	return runtime.NewHTTP(addr, func() (http.Handler, error) { return gin.Build(a.prefix, routes) }, options).Run(ctx)
}
