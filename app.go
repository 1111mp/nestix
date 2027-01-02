// Package nestix declares application modules and runs the HTTP application.
package nestix

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"os"
	"os/signal"
	"reflect"
	"slices"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/1111mp/nestix/appconfig"
	adapter "github.com/1111mp/nestix/internal/adapter/gin"
	"github.com/1111mp/nestix/internal/declaration"
	"github.com/1111mp/nestix/internal/launch"
	"github.com/1111mp/nestix/internal/runtime"
	"github.com/1111mp/nestix/route"
	"github.com/gin-gonic/gin"
	"go.uber.org/fx"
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

// ErrNotInitialized is returned when Handler is requested before Init succeeds.
var ErrNotInitialized = runtime.ErrNotInitialized

// ErrClosed is returned when an operation requires an open application.
var ErrClosed = runtime.ErrClosed

// ErrConfigurationFrozen is returned by fallible configuration setters after Init or Close.
var ErrConfigurationFrozen = errors.New("nestix: application configuration is frozen after Init or Close")

// InstallV1 installs the single entry graph at init time. Only declarations
// are shared. Every application constructs its own instances and handlers.
func InstallV1(nodes []NodeV1) {
	if assembly != nil {
		panic("nestix: duplicate generated assembly")
	}
	assembly = nodes
}

// App owns one application. Configure it before calling Init or Listen.
type App struct {
	mu            sync.Mutex
	frozen        bool
	closed        bool
	prepareErr    error
	server        *runtime.Server
	serverOptions ServerOptions
	stopTimeout   time.Duration
	lookup        appconfig.Lookup
	middleware    adapter.Middleware
	mapper        func(error) *route.Error
	root          Module
	prefix        string
	used          atomic.Bool
}

// ServerOptions configures only the HTTP server owned by Listen/ListenContext.
// External servers using Handler must configure their own transport limits.
type ServerOptions = runtime.HTTPOptions

// DefaultServerOptions returns a fresh copy of the existing defaults. Start
// here when changing a subset of fields; SetServerOptions replaces the whole value.
func DefaultServerOptions() ServerOptions { return runtime.DefaultHTTPOptions() }

// New records the root declaration without running constructors or opening sockets.
func New(root Module) *App {
	return &App{root: root, serverOptions: DefaultServerOptions(), middleware: adapter.Middleware{ErrorLogger: slog.Default()}}
}

// SetServerOptions validates and copies all transport settings before Init or
// Listen. Invalid/frozen configurations return errors without changing the app.
// Zero/negative HTTP timeouts follow net/http.Server semantics, not defaults merging.
func (a *App) SetServerOptions(options ServerOptions) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.frozen {
		return ErrConfigurationFrozen
	}
	if err := options.Validate(); err != nil {
		return err
	}
	a.serverOptions = options
	return nil
}

// SetStopTimeout configures the shared HTTP drain/resource cleanup budget before
// Init or Listen. Zero restores the default 15 seconds; negative values fail.
// Close(ctx) still only bounds that caller's wait. The budget also supplies the
// existing startup rollback reserve; it cannot interrupt blocked constructors.
func (a *App) SetStopTimeout(timeout time.Duration) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.frozen {
		return ErrConfigurationFrozen
	}
	if timeout < 0 {
		return errors.New("nestix: stop timeout must not be negative")
	}
	a.stopTimeout = timeout
	return nil
}

// SetRequestTimeout limits matched endpoint execution before response handling.
// Zero disables the default; negative values fail. Configure before Init/Listen.
// Expiry sends 408 REQUEST_TIMEOUT and cancels the business context, but does
// not forcibly stop business code. Middleware, body I/O and response handling
// are not interrupted. Enabled routes use request snapshots and framework DTO
// binding, not direct Request.Body access. See docs/guides/request-timeout.md.
func (a *App) SetRequestTimeout(timeout time.Duration) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.frozen {
		return ErrConfigurationFrozen
	}
	if timeout < 0 {
		return errors.New("nestix: request timeout must not be negative")
	}
	a.middleware.RequestTimeout = timeout
	return nil
}

// SetRequestTimeoutFor overrides the default for an exact method and template
// without the global prefix. Zero exempts the route. Unknown routes fail Init.
func (a *App) SetRequestTimeoutFor(method, path string, timeout time.Duration) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.frozen {
		return ErrConfigurationFrozen
	}
	if timeout < 0 {
		return errors.New("nestix: request timeout must not be negative")
	}
	if a.middleware.RouteTimeouts == nil {
		a.middleware.RouteTimeouts = make(map[adapter.Endpoint]time.Duration)
	}
	a.middleware.RouteTimeouts[adapter.Endpoint{Method: method, Path: path}] = timeout
	return nil
}

// SetErrorLogger configures HTTP fault diagnostics before Init or Listen.
// New captures slog.Default(); nil disables diagnostics. Client responses and
// Filter matching are unchanged. Handlers run synchronously and may be concurrent.
func (a *App) SetErrorLogger(logger *slog.Logger) {
	a.configure(func() { a.middleware.ErrorLogger = logger })
}

// SetConfigLookup sets the configuration source before Init or Listen.
// Passing nil restores os.LookupEnv. A custom lookup replaces it completely.
func (a *App) SetConfigLookup(fn appconfig.Lookup) { a.configure(func() { a.lookup = fn }) }

// UseGlobalGuards appends caller-constructed instances after module guards.
// Module guards run root first, then in breadth-first import and declaration order.
// Configure before Init or Listen. Guards run after middleware and before binding.
func (a *App) UseGlobalGuards(guards ...route.Guard) {
	a.configure(func() { a.middleware.Guards = append(a.middleware.Guards, guards...) })
}

// UseGuards is the compatibility spelling of UseGlobalGuards.
func (a *App) UseGuards(guards ...route.Guard) { a.UseGlobalGuards(guards...) }

// UseGlobalFilters registers instances after module filters. Matching runs
// in reverse order, after method and controller filters have declined.
// Middleware panics and unknown routes use only global instances which need no endpoint scope.
func (a *App) UseGlobalFilters(filters ...route.ExceptionFilter) {
	a.configure(func() { a.middleware.Filters = append(a.middleware.Filters, filters...) })
}

// UseInterceptors is the compatibility spelling of UseGlobalInterceptors.
func (a *App) UseInterceptors(chain ...route.Interceptor) {
	a.UseGlobalInterceptors(chain...)
}

// UseGlobalInterceptors appends functions after module interceptors in call order.
// They wrap controller and method annotations, then UseInterceptorsFor,
// input binding, validation and the controller.
func (a *App) UseGlobalInterceptors(chain ...route.Interceptor) {
	a.configure(func() { a.middleware.Interceptors = append(a.middleware.Interceptors, chain...) })
}

// UseInterceptorsFor appends interceptors for an exact method and template
// without the global prefix, as in UseFor. Unknown routes fail at startup.
func (a *App) UseInterceptorsFor(method, path string, chain ...route.Interceptor) {
	if len(chain) == 0 {
		return
	}
	a.configure(func() {
		if a.middleware.RouteInterceptors == nil {
			a.middleware.RouteInterceptors = make(map[adapter.Endpoint][]route.Interceptor)
		}
		key := adapter.Endpoint{Method: method, Path: path}
		a.middleware.RouteInterceptors[key] = append(a.middleware.RouteInterceptors[key], chain...)
	})
}

// Use appends global Gin middleware, including for unmatched requests.
// Configure before Init or Listen. Call c.Abort() and return to stop the chain.
func (a *App) Use(handlers ...gin.HandlerFunc) {
	a.configure(func() { a.middleware.Global = append(a.middleware.Global, handlers...) })
}

// UseFor appends middleware after the global chain for one exact method and
// route template, e.g. GET /users/:id without the global prefix. Listen
// fails before serving if a registered template does not exist.
func (a *App) UseFor(method, path string, handlers ...gin.HandlerFunc) {
	if len(handlers) == 0 {
		return
	}
	a.configure(func() {
		if a.middleware.Routes == nil {
			a.middleware.Routes = make(map[adapter.Endpoint]gin.HandlersChain)
		}
		key := adapter.Endpoint{Method: method, Path: path}
		a.middleware.Routes[key] = append(a.middleware.Routes[key], handlers...)
	})
}

// SetErrorMapper configures this app before Init or Listen. The mapper receives
// unmatched endpoint errors concurrently. Return nil for the default
// errors.As lookup, or a client-safe code and status in [400, 599].
// Passing nil removes the mapper.
func (a *App) SetErrorMapper(fn func(error) *route.Error) { a.configure(func() { a.mapper = fn }) }

// SetBodyLimit sets the maximum JSON and URL-encoded form body size in bytes before Init or Listen.
// Zero restores the default 1 MiB. Negative values fail handler construction.
// This only limits framework JSON and form binding, not manually read request bodies.
func (a *App) SetBodyLimit(bytes int64) { a.configure(func() { a.middleware.BodyLimit = bytes }) }

// SetGlobalPrefix sets the common path prefix for all controllers.
func (a *App) SetGlobalPrefix(prefix string) { a.configure(func() { a.prefix = prefix }) }

// Init constructs the generated graph, validates routes and starts resources
// once, without opening a listener. Concurrent callers share the first attempt.
// The first caller's context controls startup; other contexts only bound waits.
// A failed startup attempt is retained; create a new App rather than retrying it.
func (a *App) Init(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s, err := a.prepare()
	if err == nil {
		err = s.Init(ctx)
	}
	return startupFailure(err)
}

// Handler returns the application's HTTP handler after Init succeeds.
// It can be used with httptest or mounted on another HTTP server. The owner of
// that server must shut it down before calling Close. Direct ServeHTTP calls
// must also finish before Close; the returned handler is not revoked.
func (a *App) Handler() (http.Handler, error) {
	a.mu.Lock()
	s, err, closed := a.server, a.prepareErr, a.closed
	a.mu.Unlock()
	if closed {
		return nil, ErrClosed
	}
	if err != nil {
		return nil, startupFailure(err)
	}
	if s == nil {
		return nil, ErrNotInitialized
	}
	h, err := s.Handler()
	return h, startupFailure(err)
}

// Close drains the owned HTTP server and stops resources once. External servers
// and direct Handler calls must finish first. ctx bounds this caller's
// wait; shared cleanup continues under the application stop budget. Close does
// not wait for business executions that outlive their HTTP requests.
// Close before Init prevents later initialization. Constructors/lifecycle hooks
// must not synchronously close their own App; hooks using their supplied
// context receive an error rather than waiting on themselves.
func (a *App) Close(ctx context.Context) error {
	a.mu.Lock()
	s := a.server
	if s == nil {
		a.closed, a.frozen = true, true
	}
	a.mu.Unlock()
	if s == nil {
		return nil
	}
	return s.Close(ctx)
}

// Listen serves until an interrupt, SIGTERM or a server error.
// Provider construction errors are returned before listening and can be
// inspected with errors.Is or errors.As.
func (a *App) Listen(addr string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	launch.WatchParent(stop)
	return a.ListenContext(ctx, addr)
}

// ListenContext serves until ctx is cancelled, Close is called or the server
// fails, then drains and stops the app. A successful Init can precede it.
func (a *App) ListenContext(ctx context.Context, addr string) error { return a.run(ctx, addr) }

func (a *App) run(ctx context.Context, addr string) error {
	if !a.used.CompareAndSwap(false, true) {
		return errors.New("nestix: application already run")
	}

	if err := ctx.Err(); err != nil {
		return errors.Join(err, a.Close(context.WithoutCancel(ctx)))
	}
	a.mu.Lock()
	forward := !a.frozen && a.needsAssembly()
	a.mu.Unlock()
	if forward {
		return handoff()
	}
	s, err := a.prepare()
	if err == nil {
		err = s.RunAt(ctx, addr)
	}
	return startupFailure(err)
}

// prepare freezes private copies of registration slices/maps before the lazy
// runtime is published. No constructors or lifecycle hooks run under App.mu.
func (a *App) prepare() (*runtime.Server, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed {
		return nil, ErrClosed
	}
	if a.server != nil || a.prepareErr != nil {
		return a.server, a.prepareErr
	}
	a.frozen = true
	if a.needsAssembly() {
		a.prepareErr = errors.New("missing generated module assembly: generate the application before calling Init")
		return nil, a.prepareErr
	}
	mw := cloneMiddleware(a.middleware)
	prefix, mapper := a.prefix, a.mapper
	var routes []route.Route
	options, err := runtime.Assembly(assembly, &routes, a.lookup, &mw.Guards, &mw.Filters, &mw.Interceptors)
	if err != nil {
		a.prepareErr = err
		return nil, err
	}
	if a.stopTimeout > 0 {
		options = fx.Options(options, fx.StopTimeout(a.stopTimeout))
	}
	a.server = runtime.NewHTTPWithOptions("", func() (http.Handler, error) {
		return adapter.BuildWithMapper(prefix, routes, mapper, mw)
	}, a.serverOptions, options)
	return a.server, nil
}

func (a *App) needsAssembly() bool {
	if assembly != nil {
		return false
	}
	_, err := os.Stat("nestix.yaml")
	m := a.root
	return launch.Forwarded() || !errors.Is(err, os.ErrNotExist) || len(m.Imports)+len(m.Providers)+len(m.Controllers)+len(m.Exports) != 0
}

func (a *App) configure(change func()) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.frozen {
		panic("nestix: application configuration is frozen after Init or Close")
	}
	change()
}

func cloneMiddleware(m adapter.Middleware) adapter.Middleware {
	m.RouteTimeouts = maps.Clone(m.RouteTimeouts)
	m.Guards = slices.Clone(m.Guards)
	m.Filters = slices.Clone(m.Filters)
	m.Interceptors = slices.Clone(m.Interceptors)
	m.Global = slices.Clone(m.Global)
	m.Routes = maps.Clone(m.Routes)
	for key, chain := range m.Routes {
		m.Routes[key] = slices.Clone(chain)
	}
	m.RouteInterceptors = maps.Clone(m.RouteInterceptors)
	for key, chain := range m.RouteInterceptors {
		m.RouteInterceptors[key] = slices.Clone(chain)
	}
	return m
}

func startupFailure(err error) error {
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
	a.mu.Lock()
	prefix, mapper, mw := a.prefix, a.mapper, cloneMiddleware(a.middleware)
	a.mu.Unlock()
	return adapter.BuildWithMapper(prefix, routes, mapper, mw)
}
