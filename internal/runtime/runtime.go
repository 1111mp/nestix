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

// Server owns one graph. Initialization, direct HTTP use and listening share
// the same resources and shutdown sequence.
type Server struct {
	mu          sync.Mutex
	addr        string
	build       func() (http.Handler, error)
	options     []fx.Option
	app         *fx.App
	hooks       lifecycle
	http        *http.Server
	httpOptions HTTPOptions
	shutdown    func(context.Context) error
	dev         *launch.Development

	initDone   chan struct{}
	initErr    error
	initCancel context.CancelFunc
	started    bool
	stopDone   chan struct{}
	stopErr    error

	used         atomic.Bool
	listenDone   chan struct{}
	listenCancel context.CancelFunc
	serving      bool
	served       chan struct{}
	serveErr     error
	listening    chan net.Addr
	closed       chan struct{}
}

// The outer Fx context retains a rollback budget. Only individual start hooks
// inherit startup cancellation and the earlier startup deadline.
type lifecycle struct {
	fx.Lifecycle
	owner    *Server
	start    context.Context
	deadline time.Time
}
type startHookKey struct{}
type stopHookKey struct{}

func (l *lifecycle) Append(h fx.Hook) {
	if start := h.OnStart; start != nil {
		h.OnStart = func(ctx context.Context) error {
			if err := l.start.Err(); err != nil {
				return err
			}
			ctx, cancel := context.WithDeadline(ctx, l.deadline)
			stop := context.AfterFunc(l.start, cancel)
			defer stop()
			defer cancel()
			err := start(context.WithValue(ctx, startHookKey{}, l.owner))
			// The cancellation bridge can win the child's deadline timer. Keep
			// the caller's actual deadline error as well as any wrapped hook error.
			if parentErr := l.start.Err(); parentErr != nil && errors.Is(err, context.Canceled) && !errors.Is(err, parentErr) {
				return errors.Join(parentErr, err)
			}
			return err
		}
	}
	if stop := h.OnStop; stop != nil {
		h.OnStop = func(ctx context.Context) error {
			return stop(context.WithValue(ctx, stopHookKey{}, l.owner))
		}
	}
	l.Lifecycle.Append(h)
}

// New records the graph without running constructors or opening a socket.
func New(addr string, handler http.Handler, options ...fx.Option) *Server {
	return NewHTTP(addr, func() (http.Handler, error) { return handler, nil }, options...)
}

// NewHTTP builds the handler after Fx constructs all singleton controllers.
func NewHTTP(addr string, build func() (http.Handler, error), options ...fx.Option) *Server {
	return NewHTTPWithOptions(addr, build, DefaultHTTPOptions(), options...)
}

// NewHTTPWithOptions captures transport settings by value. Invalid settings
// fail initialization before application constructors run.
func NewHTTPWithOptions(addr string, build func() (http.Handler, error), httpOptions HTTPOptions, options ...fx.Option) *Server {
	return &Server{addr: addr, build: build, httpOptions: httpOptions, options: append([]fx.Option(nil), options...),
		served: make(chan struct{}), closed: make(chan struct{}), listening: make(chan net.Addr, 1)}
}

func (s *Server) initialize(ctx context.Context) error {
	if err := s.httpOptions.Validate(); err != nil {
		return err
	}
	hooks := fx.Decorate(func(lc fx.Lifecycle) fx.Lifecycle {
		s.hooks.Lifecycle = lc
		s.hooks.owner = s
		return &s.hooks
	})
	s.app = fx.New(fx.NopLogger, fx.RecoverFromPanics(), hooks, fx.Options(s.options...), fx.Invoke(func(lc fx.Lifecycle) error {
		handler, err := s.build()
		if err != nil {
			return err
		}
		if handler == nil {
			return errors.New("nestix: nil HTTP handler")
		}
		s.http = &http.Server{
			Handler:           handler,
			ReadHeaderTimeout: s.httpOptions.ReadHeaderTimeout,
			ReadTimeout:       s.httpOptions.ReadTimeout,
			WriteTimeout:      s.httpOptions.WriteTimeout,
			IdleTimeout:       s.httpOptions.IdleTimeout,
			MaxHeaderBytes:    s.httpOptions.MaxHeaderBytes,
		}
		if h, ok := handler.(interface{ DevLog() *launch.Development }); ok {
			s.dev = h.DevLog()
			if s.dev != nil {
				drainDevPreconnects(s.http)
			}
		}
		s.shutdown = prepareHTTPShutdown(s.http)
		// Check cancellation after the preceding successful hooks are recorded, so
		// Fx also rolls back a hook which cancels startup and returns nil.
		lc.Append(fx.StartHook(func(context.Context) error { return ctx.Err() }))
		return nil
	}))
	s.hooks.start = ctx
	s.hooks.deadline = time.Now().Add(s.app.StartTimeout())
	if deadline, ok := ctx.Deadline(); ok && deadline.Before(s.hooks.deadline) {
		s.hooks.deadline = deadline
	}
	base := context.WithoutCancel(ctx)
	start, cancel := context.WithDeadline(base, s.hooks.deadline.Add(s.app.StopTimeout()))
	defer cancel()
	return s.app.Start(start)
}

// Run initializes and listens at the address supplied to New.
func (s *Server) Run(ctx context.Context) error { return s.RunAt(ctx, s.addr) }

// RunAt reuses an initialized graph and serves until cancellation or Close.
func (s *Server) RunAt(ctx context.Context, addr string) error {
	if !s.used.CompareAndSwap(false, true) {
		return errors.New("nestix: server already run")
	}
	if err := ctx.Err(); err != nil {
		return errors.Join(err, s.Close(context.WithoutCancel(ctx)))
	}
	if err := s.Init(ctx); err != nil {
		if ctx.Err() == context.Canceled && errors.Is(err, context.Canceled) {
			return nil
		}
		return err
	}
	if err := ctx.Err(); err != nil {
		return s.Close(context.WithoutCancel(ctx))
	}
	if err := s.listen(ctx, addr); err != nil {
		return errors.Join(err, s.Close(context.WithoutCancel(ctx)))
	}
	select {
	case <-ctx.Done():
	case <-s.served:
	case <-s.closed:
	}
	return errors.Join(s.serveResult(), s.Close(context.WithoutCancel(ctx)))
}

func (s *Server) listen(ctx context.Context, addr string) error {
	s.mu.Lock()
	if s.stopDone != nil {
		s.mu.Unlock()
		return ErrClosed
	}
	listen, cancel := context.WithCancel(ctx)
	s.listenCancel = cancel
	s.listenDone = make(chan struct{})
	s.mu.Unlock()

	ln, err := launch.Listen(listen, addr, s.dev)
	cancel()
	s.mu.Lock()
	defer s.mu.Unlock()
	defer close(s.listenDone)
	s.listenCancel = nil
	if err != nil {
		return fmt.Errorf("nestix: listen %s: %w", addr, err)
	}
	if s.stopDone != nil {
		_ = ln.Close()
		return ErrClosed
	}
	s.serving = true
	go func() {
		err := s.http.Serve(ln)
		s.mu.Lock()
		s.serveErr = err
		s.mu.Unlock()
		close(s.served)
	}()
	s.listening <- ln.Addr()
	return nil
}

func (s *Server) serveResult() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if errors.Is(s.serveErr, http.ErrServerClosed) {
		return nil
	}
	return s.serveErr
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
