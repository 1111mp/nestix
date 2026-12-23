// Package shop is the demo's experimental composition root.
package shop

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/1111mp/gin-app/prototype/a02/server"
	"go.uber.org/fx"
)

type Module struct {
	name   string
	wiring fx.Option
}

type App struct {
	routes    registry
	runtime   *fx.App
	handler   http.Handler
	served    chan error
	listening chan net.Addr
}

func (a *App) Handler() http.Handler { return a.handler }

// Build resolves the graph and checks routes. Only Start may acquire resources.
func Build(addr string, modules ...Module) (*App, error) {
	var routes registry
	opts := []fx.Option{fx.NopLogger, fx.Supply(&routes)}
	names := make([]string, 0, len(modules))
	seen := make(map[string]int)
	for i, m := range modules {
		if m.name == "" || m.wiring == nil {
			return nil, fmt.Errorf("invalid module at index %d", i)
		}
		if prev, ok := seen[m.name]; ok {
			return nil, fmt.Errorf("duplicate module %q at indices %d and %d", m.name, prev, i)
		}
		names = append(names, m.name)
		seen[m.name] = i
		opts = append(opts, fx.Module(m.name, m.wiring))
	}
	a := &App{served: make(chan error, 1), listening: make(chan net.Addr, 1)}
	// Fx runs the parent invoke after all module invokes, so HTTP starts
	// last and drains before any service is stopped.
	opts = append(opts, fx.Invoke(func(lc fx.Lifecycle) error {
		router, err := server.Build(nil, routes...)
		if err != nil {
			return err
		}
		a.routes = routes
		a.handler = router.Handler()
		srv := &http.Server{Addr: addr, Handler: a.handler, ReadHeaderTimeout: 5 * time.Second}
		lc.Append(fx.Hook{
			OnStart: func(ctx context.Context) error {
				var config net.ListenConfig
				ln, err := config.Listen(ctx, "tcp", addr)
				if err != nil {
					return fmt.Errorf("listen %s: %w", addr, err)
				}
				go func() { a.served <- srv.Serve(ln) }()
				a.listening <- ln.Addr()
				return nil
			},
			OnStop: func(ctx context.Context) error {
				if err := srv.Shutdown(ctx); err != nil {
					return errors.Join(err, srv.Close())
				}
				return nil
			},
		})
		return nil
	}))
	a.runtime = fx.New(opts...)
	if err := a.runtime.Err(); err != nil {
		return nil, fmt.Errorf("build modules [%s]: %w", strings.Join(names, ", "), err)
	}
	return a, nil
}

// Run serves once until cancellation or a listener failure.
func (a *App) Run(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	// Fx reuses the start context for rollback. A signal must not cancel
	// cleanup halfway through startup. Handle it immediately after Start.
	start, cancel := context.WithTimeout(context.WithoutCancel(ctx), a.runtime.StartTimeout())
	// Fx rolls back completed hooks on startup failure.
	err := a.runtime.Start(start)
	cancel()
	if err != nil {
		return err
	}
	select {
	case <-ctx.Done():
	case err = <-a.served:
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
	}
	stop, cancel := context.WithTimeout(context.WithoutCancel(ctx), a.runtime.StopTimeout())
	defer cancel()
	return errors.Join(err, a.runtime.Stop(stop))
}

// Listening reports the bound address once the HTTP hook has acquired it.
func (a *App) Listening() <-chan net.Addr { return a.listening }

func (a *App) RouteList() []string {
	var lines []string
	for _, m := range a.routes {
		for _, r := range m.Spec() {
			lines = append(lines, fmt.Sprintf("%s %s -> %s %s", r.Method, r.Path, r.Source, r.Handler))
		}
	}
	return lines
}
