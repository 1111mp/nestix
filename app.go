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
	adapter "github.com/1111mp/nestix/internal/adapter/gin"
	"github.com/1111mp/nestix/internal/declaration"
	"github.com/1111mp/nestix/internal/launch"
	"github.com/1111mp/nestix/internal/runtime"
	"github.com/1111mp/nestix/route"
	"github.com/gin-gonic/gin"
)

// Module describes a package-level declaration consumed by the generator.
type Module = declaration.Module

// Value wraps a module option as a zero-input provider. Reference values
// retain their identity across applications. Use a factory for per-app state.
func Value[T any](v T) func() T { return func() T { return v } }

// GlobalGuard marks a struct or factory in Module.Providers for application-wide
// execution. Its dependencies resolve in the declaring module. The generator
// reads the marker, preserving the original factory in dynamic provider slots.
func GlobalGuard(provider any) any { return provider }

// GlobalInterceptor marks a provider for app-wide interception. Dependencies
// resolve in the declaring module, as for GlobalGuard.
func GlobalInterceptor(provider any) any { return provider }

// GlobalPipe marks a provider for all HTTP inputs, before local pipes.
func GlobalPipe(provider any) any { return provider }

// GlobalFilter marks a struct or factory for app-wide exception handling.
// Dependencies resolve in the declaring module, as for GlobalGuard.
func GlobalFilter(provider any) any { return provider }

// Export publishes an exact type to importers, or to all modules if Global.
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
	lookup     appconfig.Lookup
	middleware adapter.Middleware
	mapper     func(error) *route.Error
	root       Module
	prefix     string
	used       atomic.Bool
}

// New records the root declaration without running constructors or opening sockets.
func New(root Module) *App { return &App{root: root} }

// SetConfigLookup sets the configuration source before Listen.
// Passing nil restores os.LookupEnv. A custom lookup replaces it completely.
func (a *App) SetConfigLookup(fn appconfig.Lookup) { a.lookup = fn }

// UseGlobalGuards appends caller-constructed instances after module guards.
// Module guards run root first, then in breadth-first import and declaration order.
// Configure before Listen. Guards run after middleware and before binding.
func (a *App) UseGlobalGuards(guards ...route.Guard) {
	a.middleware.Guards = append(a.middleware.Guards, guards...)
}

// UseGuards is the compatibility spelling of UseGlobalGuards.
func (a *App) UseGuards(guards ...route.Guard) { a.UseGlobalGuards(guards...) }

// UseGlobalFilters registers instances after module filters. Matching runs
// in reverse order, after method and controller filters have declined.
func (a *App) UseGlobalFilters(filters ...route.ExceptionFilter) {
	a.middleware.Filters = append(a.middleware.Filters, filters...)
}

// UseInterceptors is the compatibility spelling of UseGlobalInterceptors.
func (a *App) UseInterceptors(chain ...route.Interceptor) {
	a.UseGlobalInterceptors(chain...)
}

// UseGlobalInterceptors appends functions after module interceptors in call order.
// They wrap controller and method annotations, then UseInterceptorsFor,
// input binding, validation and the controller.
func (a *App) UseGlobalInterceptors(chain ...route.Interceptor) {
	a.middleware.Interceptors = append(a.middleware.Interceptors, chain...)
}

// UseInterceptorsFor appends interceptors for an exact method and template
// without the global prefix, as in UseFor. Unknown routes fail at startup.
func (a *App) UseInterceptorsFor(method, path string, chain ...route.Interceptor) {
	if len(chain) == 0 {
		return
	}
	if a.middleware.RouteInterceptors == nil {
		a.middleware.RouteInterceptors = make(map[adapter.Endpoint][]route.Interceptor)
	}
	key := adapter.Endpoint{Method: method, Path: path}
	a.middleware.RouteInterceptors[key] = append(a.middleware.RouteInterceptors[key], chain...)
}

// Use appends global Gin middleware, including for unmatched requests.
// Configure before Listen. Call c.Abort() and return to stop the chain.
func (a *App) Use(handlers ...gin.HandlerFunc) {
	a.middleware.Global = append(a.middleware.Global, handlers...)
}

// UseFor appends middleware after the global chain for one exact method and
// route template, e.g. GET /users/:id without the global prefix. Listen
// fails before serving if a registered template does not exist.
func (a *App) UseFor(method, path string, handlers ...gin.HandlerFunc) {
	if len(handlers) == 0 {
		return
	}
	if a.middleware.Routes == nil {
		a.middleware.Routes = make(map[adapter.Endpoint]gin.HandlersChain)
	}
	key := adapter.Endpoint{Method: method, Path: path}
	a.middleware.Routes[key] = append(a.middleware.Routes[key], handlers...)
}

// SetJSONBodyLimit sets the maximum bytes read by JSON binding (default 1 MiB).
// Non-positive limits fail at startup.
func (a *App) SetJSONBodyLimit(bytes int64) { a.middleware.JSONLimit = &bytes }

// SetJSONBodyLimitFor overrides the limit for one POST or PUT template
// without the global prefix. The limit must be positive.
func (a *App) SetJSONBodyLimitFor(method, path string, bytes int64) {
	a.middleware.BodyFor(method, path).Limit = &bytes
}

// SkipBodyFor disables body reads, media type checks and JSON limits for one
// POST or PUT template without the global prefix. Only empty or query/URI-only
// DTOs are eligible. An incompatible route or limit fails at startup.
func (a *App) SkipBodyFor(method, path string) {
	a.middleware.BodyFor(method, path).Skip = true
}

// SetErrorMapper configures this app before Listen. The mapper receives
// unmatched endpoint errors concurrently. Return nil for the default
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
	options, err := runtime.Assembly(assembly, &routes, a.lookup, &a.middleware.Guards, &a.middleware.Filters, &a.middleware.Interceptors)
	if err != nil {
		return err
	}
	err = runtime.NewHTTP(addr, func() (http.Handler, error) { return a.handler(routes) }, options).Run(ctx)
	var configErr *appconfig.Error
	if errors.As(err, &configErr) && configErr != nil {
		return &startupError{configErr, err}
	}
	var providerErr *runtime.ProviderError
	if errors.As(err, &providerErr) && providerErr != nil {
		return &startupError{providerErr, err}
	}
	return err
}

// Show only the relevant diagnostic (configuration errors take priority), while
// preserving the original chain for errors.Is and errors.As.
type startupError struct {
	diagnostic error
	cause      error
}

func (e *startupError) Error() string { return e.diagnostic.Error() }
func (e *startupError) Unwrap() error { return e.cause }

func (a *App) handler(routes []route.Route) (http.Handler, error) {
	return adapter.BuildWithMapper(a.prefix, routes, a.mapper, a.middleware)
}
