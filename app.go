// Package nestix declares application modules and runs the HTTP application.
package nestix

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"reflect"
	"sync/atomic"
	"syscall"

	"github.com/1111mp/nestix/appconfig"
	"github.com/1111mp/nestix/internal/adapter/gin"
	"github.com/1111mp/nestix/internal/launch"
	"github.com/1111mp/nestix/internal/runtime"
	"github.com/1111mp/nestix/route"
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
		panic("nestix: duplicate generated assembly")
	}
	assembly = nodes
}

// App is a single application instance. Configure it before calling Listen.
type App struct {
	lookup appconfig.Lookup
	mapper func(error) *route.Error
	root   Module
	prefix string
	used   atomic.Bool
}

// New records the root declaration without running constructors or opening sockets.
func New(root Module) *App { return &App{root: root} }

// SetConfigLookup sets the configuration source before Listen.
// Passing nil restores os.LookupEnv. A custom lookup replaces it completely.
func (a *App) SetConfigLookup(fn appconfig.Lookup) { a.lookup = fn }

// SetErrorMapper configures this app before Listen. The mapper receives
// binding and handler errors concurrently. Return nil for the default
// errors.As lookup, or a client-safe code and status in [400, 599].
// Passing nil removes the mapper.
func (a *App) SetErrorMapper(fn func(error) *route.Error) { a.mapper = fn }

// SetGlobalPrefix sets the common path prefix for all controllers.
func (a *App) SetGlobalPrefix(prefix string) { a.prefix = prefix }

// Listen serves until an interrupt, SIGTERM or a server error.
// Provider construction errors are returned before listening and can be
// inspected with errors.Is or errors.As.
func (a *App) Listen(addr string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	launch.WatchParent(stop)
	return a.run(ctx, addr)
}

func (a *App) run(ctx context.Context, addr string) error {
	if !a.used.CompareAndSwap(false, true) {
		return errors.New("nestix: application already run")
	}

	m := a.root
	if assembly == nil {
		// Keep standalone empty applications usable outside a CLI project.
		_, err := os.Stat("nestix.yaml")
		if launch.Forwarded() || !errors.Is(err, os.ErrNotExist) || len(m.Imports)+len(m.Providers)+len(m.Controllers)+len(m.Exports) != 0 {
			return handoff()
		}
	}
	var routes []route.Route
	options, err := runtime.Assembly(assembly, &routes, a.lookup)
	if err != nil {
		return err
	}
	err = runtime.NewHTTP(addr, func() (http.Handler, error) { return a.handler(routes) }, options).Run(ctx)
	var configErr *appconfig.Error
	if errors.As(err, &configErr) && configErr != nil {
		return &configStartupError{configErr, err}
	}
	return err
}

// Hide Fx diagnostics and any text added by provider wrappers, while
// preserving the original chain for errors.Is and errors.As.
type configStartupError struct {
	diagnostic *appconfig.Error
	cause      error
}

func (e *configStartupError) Error() string { return e.diagnostic.Error() }
func (e *configStartupError) Unwrap() error { return e.cause }

func (a *App) handler(routes []route.Route) (http.Handler, error) {
	return gin.BuildWithMapper(a.prefix, routes, a.mapper)
}
