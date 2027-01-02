package nestix

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/1111mp/nestix/appconfig"
	"github.com/1111mp/nestix/internal/launch"
	"github.com/1111mp/nestix/route"
	"github.com/gin-gonic/gin"
)

func lifecycleAssembly(t *testing.T, nodes []NodeV1) {
	t.Helper()
	old := assembly
	assembly = nodes
	t.Cleanup(func() { assembly = old })
}

func closeTestApp(t *testing.T, a *App) {
	t.Helper()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := a.Close(ctx); err != nil {
			t.Error(err)
		}
	})
}

func TestApplicationPublicHandlerAndIsolation(t *testing.T) {
	type key struct{}
	type service struct {
		label string
		calls atomic.Int32
	}
	var constructed atomic.Int32
	lifecycleAssembly(t, []NodeV1{
		{New: func(lookup appconfig.Lookup) *service {
			constructed.Add(1)
			label, _ := lookup("LABEL")
			return &service{label: label}
		}},
		{Inputs: []int{0}, New: func(s *service) *service { return s }, Routes: func(value any) []route.Route {
			s := value.(*service)
			return []route.Route{route.Of("POST /hello", func(ctx context.Context, in struct {
				Name string `json:"name" binding:"required"`
			}) (string, error) {
				s.calls.Add(1)
				return s.label + ":" + ctx.Value(key{}).(string) + ":" + in.Name, nil
			})}
		}},
	})
	build := func(label string) (http.Handler, *App) {
		a := New(Module{})
		closeTestApp(t, a)
		a.SetGlobalPrefix("/api")
		a.SetConfigLookup(func(name string) (string, bool) { return label, name == "LABEL" })
		a.Use(func(c *gin.Context) { c.Header("X-Trace", "middleware"); c.Next() })
		a.UseGlobalGuards(guardFunc(func(ctx context.Context, _ http.Header) (context.Context, error) {
			return context.WithValue(ctx, key{}, "viewer"), nil
		}))
		a.UseGlobalInterceptors(func(_ context.Context, next route.Next) (any, error) {
			v, err := next()
			return "wrapped:" + v.(string), err
		})
		if _, err := a.Handler(); !errors.Is(err, ErrNotInitialized) {
			t.Fatal(err)
		}
		if err := a.Init(t.Context()); err != nil {
			t.Fatal(err)
		}
		if err := a.Init(t.Context()); err != nil {
			t.Fatal(err)
		}
		h, err := a.Handler()
		if err != nil {
			t.Fatal(err)
		}
		return h, a
	}
	if constructed.Load() != 0 {
		t.Fatal("declaration ran constructors")
	}
	x, appX := build("x")
	y, _ := build("y")
	for _, tc := range []struct {
		handler http.Handler
		label   string
	}{{x, "x"}, {y, "y"}, {x, "x"}} {
		r := httptest.NewRequest("POST", "/api/hello", strings.NewReader(`{"name":"Ada"}`))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		tc.handler.ServeHTTP(w, r)
		if w.Code != 200 || w.Body.String() != `"wrapped:`+tc.label+`:viewer:Ada"` || w.Header().Get("X-Trace") != "middleware" {
			t.Fatal(w.Code, w.Body.String(), w.Header())
		}
	}
	if constructed.Load() != 2 {
		t.Fatalf("constructor calls=%d", constructed.Load())
	}
	if err := appX.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := appX.Handler(); !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}

}

func TestApplicationConcurrentInitAndFailure(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(map[bool]string{false: "success", true: "failure"}[fail], func(t *testing.T) {
			failure := errors.New("provider unavailable")
			entered, release := make(chan struct{}), make(chan struct{})
			unblock := sync.OnceFunc(func() { close(release) })
			defer unblock()
			var calls atomic.Int32
			lifecycleAssembly(t, []NodeV1{{Label: "test provider", New: func() (int, error) {
				calls.Add(1)
				close(entered)
				<-release
				if fail {
					return 0, failure
				}
				return 1, nil
			}}})
			a := New(Module{})
			closeTestApp(t, a)
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			done := make(chan error, 16)
			go func() { done <- a.Init(ctx) }()
			select {
			case <-entered:
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			if _, err := a.Handler(); !errors.Is(err, ErrNotInitialized) {
				t.Fatal(err)
			}
			for range 15 {
				go func() { done <- a.Init(ctx) }()
			}
			unblock()
			for range 16 {
				select {
				case err := <-done:
					if fail && !errors.Is(err, failure) || !fail && err != nil {
						t.Fatal(err)
					}
				case <-ctx.Done():
					t.Fatal(ctx.Err())
				}
			}
			if calls.Load() != 1 {
				t.Fatal(calls.Load())
			}
			if fail {
				if err := a.Init(ctx); !errors.Is(err, failure) {
					t.Fatal(err)
				}
				if _, err := a.Handler(); !errors.Is(err, failure) {
					t.Fatal(err)
				}
				if calls.Load() != 1 {
					t.Fatal("failed initialization retried the provider")
				}
			}
		})
	}
}

func TestApplicationConfigurationFreezes(t *testing.T) {
	lifecycleAssembly(t, []NodeV1{})
	a := New(Module{})
	closeTestApp(t, a)
	if err := a.Init(t.Context()); err != nil {
		t.Fatal(err)
	}
	pass := func(_ context.Context, next route.Next) (any, error) { return next() }
	for name, change := range map[string]func(){
		"lookup":             func() { a.SetConfigLookup(nil) },
		"prefix":             func() { a.SetGlobalPrefix("/changed") },
		"body":               func() { a.SetBodyLimit(2) },
		"mapper":             func() { a.SetErrorMapper(nil) },
		"error logger":       func() { a.SetErrorLogger(nil) },
		"middleware":         func() { a.Use(func(*gin.Context) {}) },
		"route middleware":   func() { a.UseFor("GET", "/", func(*gin.Context) {}) },
		"guards":             func() { a.UseGlobalGuards(nil) },
		"filters":            func() { a.UseGlobalFilters(nil) },
		"interceptors":       func() { a.UseGlobalInterceptors(pass) },
		"route interceptors": func() { a.UseInterceptorsFor("GET", "/", pass) },
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if p := recover(); p == nil || !strings.Contains(p.(string), "configuration is frozen") {
					t.Fatalf("panic=%v", p)
				}
			}()
			change()
		})
	}
	// A failed mutation cannot change the initialized handler's registrations.
	h, err := a.Handler()
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if w.Code != 404 {
		t.Fatal(w.Code)
	}
}

func TestApplicationCloseBeforeInit(t *testing.T) {
	var calls atomic.Int32
	lifecycleAssembly(t, []NodeV1{{New: func() int { calls.Add(1); return 1 }}})
	a := New(Module{})
	if err := a.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := a.Init(t.Context()); !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
	if _, err := a.Handler(); !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
	if err := a.ListenContext(t.Context(), "invalid"); !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
	if calls.Load() != 0 {
		t.Fatal(calls.Load())
	}
}

func TestApplicationInitThenListenFailure(t *testing.T) {
	var calls atomic.Int32
	lifecycleAssembly(t, []NodeV1{{New: func() int { calls.Add(1); return 1 }}})
	a := New(Module{})
	closeTestApp(t, a)
	if err := a.Init(t.Context()); err != nil {
		t.Fatal(err)
	}
	var addr *net.AddrError
	if err := a.ListenContext(t.Context(), "invalid"); !errors.As(err, &addr) {
		t.Fatal(err)
	}
	if calls.Load() != 1 {
		t.Fatal(calls.Load())
	}
	if _, err := a.Handler(); !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
}

func TestApplicationInitRequiresAssemblyWithoutHandoff(t *testing.T) {
	lifecycleAssembly(t, nil)
	t.Setenv("NESTIX_HANDOFF", "1")
	called := false
	a := New(Module{Providers: []any{func() int { called = true; return 1 }}})
	if err := a.Init(t.Context()); err == nil || !strings.Contains(err.Error(), "generated module assembly") || called {
		t.Fatal(err, called)
	}
	if err := a.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestApplicationCancelledInitDoesNotFreezeConfiguration(t *testing.T) {
	lifecycleAssembly(t, []NodeV1{})
	a := New(Module{})
	closeTestApp(t, a)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := a.Init(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	a.SetGlobalPrefix("/api")
	if err := a.Init(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestApplicationConstructorPanicIsRetained(t *testing.T) {
	var calls atomic.Int32
	lifecycleAssembly(t, []NodeV1{{New: func() int { calls.Add(1); panic("construction failed") }}})
	a := New(Module{})
	closeTestApp(t, a)
	for range 2 {
		if err := a.Init(t.Context()); err == nil || !strings.Contains(err.Error(), "construction failed") {
			t.Fatal(err)
		}
	}
	if calls.Load() != 1 {
		t.Fatal("panicking constructor was retried")
	}
}

func TestApplicationServerOptions(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	unblock := sync.OnceFunc(func() { close(release) })
	defer unblock()
	lifecycleAssembly(t, []NodeV1{{New: func() *struct{} { close(entered); <-release; return &struct{}{} }, Routes: func(any) []route.Route { return nil }}})
	a, b := New(Module{}), New(Module{})
	closeTestApp(t, a)
	closeTestApp(t, b)
	options := DefaultServerOptions()
	if options.ReadHeaderTimeout != 5*time.Second || options.ReadTimeout != 0 || options.WriteTimeout != 0 || options.IdleTimeout != 0 || options.MaxHeaderBytes != 0 {
		t.Fatal(options)
	}
	options.IdleTimeout = time.Minute
	if err := a.SetServerOptions(options); err != nil {
		t.Fatal(err)
	}
	options.IdleTimeout = time.Hour
	if a.serverOptions.IdleTimeout != time.Minute || b.serverOptions != DefaultServerOptions() {
		t.Fatal("configuration leaked")
	}
	invalid := ServerOptions{MaxHeaderBytes: -1}
	if err := a.SetServerOptions(invalid); err == nil || a.serverOptions.IdleTimeout != time.Minute {
		t.Fatal("invalid configuration changed app", err)
	}
	done := make(chan error, 1)
	go func() { done <- a.Init(t.Context()) }()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("constructor did not start")
	}
	if err := a.SetServerOptions(DefaultServerOptions()); !errors.Is(err, ErrConfigurationFrozen) {
		t.Fatal("not frozen during Init", err)
	}
	if err := a.SetStopTimeout(time.Second); !errors.Is(err, ErrConfigurationFrozen) {
		t.Fatal("stop budget not frozen during Init", err)
	}
	unblock()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if err := a.SetServerOptions(DefaultServerOptions()); !errors.Is(err, ErrConfigurationFrozen) {
		t.Fatal(err)
	}
	if err := b.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := b.SetServerOptions(DefaultServerOptions()); !errors.Is(err, ErrConfigurationFrozen) {
		t.Fatal(err)
	}
}

func TestServerOptionsDoNotConfigureExternalServer(t *testing.T) {
	lifecycleAssembly(t, []NodeV1{{New: func() *struct{} { return &struct{}{} }, Routes: func(any) []route.Route {
		return []route.Route{route.Of("/probe", func(ctx context.Context, _ struct{}) (int, error) {
			server, ok := ctx.Value(http.ServerContextKey).(*http.Server)
			if !ok {
				return 0, errors.New("missing external server")
			}
			return server.MaxHeaderBytes, nil
		})}
	}}})
	a := New(Module{})
	closeTestApp(t, a)
	options := DefaultServerOptions()
	options.MaxHeaderBytes = 128
	if err := a.SetServerOptions(options); err != nil {
		t.Fatal(err)
	}
	if err := a.Init(t.Context()); err != nil {
		t.Fatal(err)
	}
	h, err := a.Handler()
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewUnstartedServer(h)
	server.Config.MaxHeaderBytes = 2048
	server.Start()
	defer server.Close()
	resp, err := server.Client().Get(server.URL + "/probe")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil || string(body) != "2048" || resp.StatusCode != 200 {
		t.Fatal(string(body), err, resp.StatusCode)
	}
}

func TestApplicationStopTimeoutConfiguration(t *testing.T) {
	a, b := New(Module{}), New(Module{})
	if err := a.SetStopTimeout(time.Second); err != nil {
		t.Fatal(err)
	}
	if err := a.SetStopTimeout(-time.Second); err == nil || a.stopTimeout != time.Second {
		t.Fatal("invalid budget changed configuration", err)
	}
	if b.stopTimeout != 0 {
		t.Fatal("budget leaked between apps")
	}
	if err := a.SetStopTimeout(0); err != nil || a.stopTimeout != 0 {
		t.Fatal("default not restored", err)
	}
	if err := a.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := a.SetStopTimeout(time.Second); !errors.Is(err, ErrConfigurationFrozen) {
		t.Fatal(err)
	}
}

type stopTimeoutBenchWriter struct{ header http.Header }

func (w *stopTimeoutBenchWriter) Header() http.Header       { return w.header }
func (*stopTimeoutBenchWriter) WriteHeader(int)             {}
func (*stopTimeoutBenchWriter) Write(p []byte) (int, error) { return len(p), nil }

func BenchmarkApplicationStopTimeout(b *testing.B) {
	b.Setenv(launch.Marker, "")
	b.Setenv(launch.ReadyMarker, "")
	old := assembly
	b.Cleanup(func() { assembly = old })
	assembly = []NodeV1{{New: func() *struct{} { return &struct{}{} }, Routes: func(any) []route.Route {
		return []route.Route{route.Of("/probe", func(context.Context, struct{}) (string, error) { return "ok", nil })}
	}}}
	for _, mode := range []string{"Default", "Configured"} {
		for _, parallel := range []bool{false, true} {
			b.Run(fmt.Sprintf("%s/Parallel=%v", mode, parallel), func(b *testing.B) {
				app := New(Module{})
				if mode == "Configured" {
					if err := app.SetStopTimeout(time.Minute); err != nil {
						b.Fatal(err)
					}
				}
				if err := app.Init(b.Context()); err != nil {
					b.Fatal(err)
				}
				b.Cleanup(func() {
					ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
					defer cancel()
					if err := app.Close(ctx); err != nil {
						b.Error(err)
					}
				})
				handler, err := app.Handler()
				if err != nil {
					b.Fatal(err)
				}
				run := func(step func() bool) {
					req := httptest.NewRequest("GET", "/probe", nil)
					w := &stopTimeoutBenchWriter{header: make(http.Header)}
					for step() {
						clear(w.header)
						handler.ServeHTTP(w, req)
					}
				}
				b.ReportAllocs()
				b.ResetTimer()
				if parallel {
					b.RunParallel(func(pb *testing.PB) { run(pb.Next) })
					return
				}
				run(b.Loop)
			})
		}
	}
}
