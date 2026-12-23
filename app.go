// Package ginapp declares application modules and runs the HTTP application.
package ginapp

import (
	"context"
	"errors"
	"os"
	"os/signal"
	"reflect"
	"sync/atomic"
	"syscall"

	"github.com/1111mp/gin-app/internal/adapter/gin"
	"github.com/1111mp/gin-app/internal/runtime"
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
	return a.run(ctx, addr)
}

func (a *App) run(ctx context.Context, addr string) error {
	if !a.used.CompareAndSwap(false, true) {
		return errors.New("ginapp: application already run")
	}
	// Until generated assembly is installed, never silently drop declarations.
	m := a.root
	if len(m.Imports)+len(m.Providers)+len(m.Controllers)+len(m.Exports) != 0 {
		return errors.New("ginapp: missing generated module assembly")
	}
	handler, err := gin.Build(a.prefix, nil)
	if err != nil {
		return err
	}
	return runtime.New(addr, handler).Run(ctx)
}
