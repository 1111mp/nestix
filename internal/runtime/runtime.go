// Package runtime owns the Fx lifecycle and the HTTP listener.
package runtime

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/1111mp/nestix/internal/launch"
	"go.uber.org/fx"
)

// Server runs one Fx graph. HTTP starts last and drains before services stop.
type Server struct {
	app       *fx.App
	used      atomic.Bool
	hooks     lifecycle
	served    chan error
	listening chan net.Addr
}

// Fx uses the same context for startup and automatic rollback. Give hooks
// the earlier startup deadline and leave Fx a stop budget for cleanup.
type lifecycle struct {
	fx.Lifecycle
	deadline time.Time
}

func (l *lifecycle) Append(h fx.Hook) {
	if start := h.OnStart; start != nil {
		h.OnStart = func(ctx context.Context) error {
			ctx, cancel := context.WithDeadline(ctx, l.deadline)
			defer cancel()
			if err := ctx.Err(); err != nil {
				return err
			}
			return start(ctx)
		}
	}
	l.Lifecycle.Append(h)
}

// New builds the graph without starting its resources.
func New(addr string, handler http.Handler, options ...fx.Option) *Server {
	return NewHTTP(addr, func() (http.Handler, error) { return handler, nil }, options...)
}

// NewHTTP binds routes after Fx has constructed all controllers.
func NewHTTP(addr string, build func() (http.Handler, error), options ...fx.Option) *Server {
	s := &Server{served: make(chan error, 1), listening: make(chan net.Addr, 1)}
	hooks := fx.Decorate(func(lc fx.Lifecycle) fx.Lifecycle {
		s.hooks.Lifecycle = lc
		return &s.hooks
	})
	s.app = fx.New(fx.NopLogger, hooks, fx.Options(options...), fx.Invoke(func(lc fx.Lifecycle) error {
		handler, err := build()
		if err != nil {
			return err
		}
		httpServer := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second}
		var dev *launch.Development
		if h, ok := handler.(interface{ DevLog() *launch.Development }); ok {
			dev = h.DevLog()
			if dev != nil {
				drainDevPreconnects(httpServer)
			}
		}
		shutdown := trackHandlers(httpServer)
		lc.Append(fx.Hook{
			OnStart: func(ctx context.Context) error {
				ln, err := launch.Listen(ctx, addr, dev)
				if err != nil {
					return fmt.Errorf("nestix: listen %s: %w", addr, err)
				}
				go func() {
					defer close(s.served)
					s.served <- httpServer.Serve(ln)
				}()
				s.listening <- ln.Addr()
				return nil
			},
			OnStop: func(ctx context.Context) error {
				defer dev.Close()
				err := shutdown(ctx)
				// Even if Shutdown preceded Serve, wait for the listener to close.
				<-s.served
				return err
			},
		})
		return nil
	}))
	return s
}

// Close interrupts I/O but does not wait for handlers. ConnState can lag
// ServeHTTP (e.g. net/http delays closing a connection with an unread body).
// Count handlers directly and block late dispatch once forced shutdown starts.
func trackHandlers(s *http.Server) func(context.Context) error {
	base, cancel := context.WithCancel(context.Background())
	s.BaseContext = func(net.Listener) context.Context { return base }
	handler := s.Handler
	if handler == nil {
		handler = http.DefaultServeMux
	}
	var mu sync.Mutex
	var active int
	var stopping bool
	done := make(chan struct{})
	s.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		if stopping {
			mu.Unlock()
			return
		}
		active++
		mu.Unlock()
		defer func() {
			mu.Lock()
			active--
			if stopping && active == 0 {
				close(done)
			}
			mu.Unlock()
		}()
		handler.ServeHTTP(w, r)
	})
	return func(ctx context.Context) error {
		defer cancel()
		// Fx checks the parent deadline before every subsequent OnStop.
		// Reserve up to 1s: half for cancellation, half for resource hooks.
		deadline, ok := ctx.Deadline()
		if !ok {
			return s.Shutdown(ctx)
		}
		reserve := min(max(time.Until(deadline), 0)/5, time.Second)
		drain, finish := context.WithDeadline(ctx, deadline.Add(-reserve))
		defer finish()
		if err := s.Shutdown(drain); err != nil {
			err = errors.Join(err, s.Close())
			cancel() // also wake handlers with unread request bodies
			mu.Lock()
			stopping = true
			if active == 0 {
				close(done)
			}
			mu.Unlock()
			wait, stop := context.WithDeadline(ctx, deadline.Add(-reserve/2))
			defer stop()
			select {
			case <-done:
			case <-wait.Done():
				return errors.Join(err, errors.New("nestix: HTTP handlers still active after forced shutdown"))
			}
			return err
		}
		return nil
	}
}

// Run handles cancellation after Start. Fx reuses the start context for
// rollback, so a shutdown signal must not invalidate that context.
func (s *Server) Run(ctx context.Context) error {
	if !s.used.CompareAndSwap(false, true) {
		return errors.New("nestix: server already run")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	base := context.WithoutCancel(ctx)
	s.hooks.deadline = time.Now().Add(s.app.StartTimeout())
	start, cancel := context.WithDeadline(base, s.hooks.deadline.Add(s.app.StopTimeout()))
	err := s.app.Start(start)
	cancel()
	if err != nil {
		return err // Fx has already rolled back successful hooks.
	}
	select {
	case <-ctx.Done():
	case err = <-s.served:
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
	}
	stop, cancel := context.WithTimeout(base, s.app.StopTimeout())
	defer cancel()
	return errors.Join(err, s.app.Stop(stop))
}

// Browsers may open spare TCP connections without sending a request.
// Shutdown otherwise waits for their header timeout on every dev restart.
// Leave active requests and idle keep-alives to net/http.
func drainDevPreconnects(s *http.Server) {
	var mu sync.Mutex
	pending := make(map[net.Conn]struct{})
	s.ConnState = func(c net.Conn, state http.ConnState) {
		mu.Lock()
		defer mu.Unlock()
		switch state {
		case http.StateNew:
			if pending == nil {
				// Accept may race the shutdown callback.
				c.Close()
				return
			}
			pending[c] = struct{}{}
		case http.StateActive, http.StateClosed:
			delete(pending, c)
		}
	}
	s.RegisterOnShutdown(func() {
		mu.Lock()
		defer mu.Unlock()
		for c := range pending {
			c.Close()
		}
		pending = nil
	})
}
