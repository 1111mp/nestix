package nestix

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"strings"
	"testing"
)

func TestListen(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	app := New(Module{})
	app.SetGlobalPrefix("/api")
	var op *net.OpError
	if err := app.Listen(ln.Addr().String()); !errors.As(err, &op) {
		t.Fatalf("expected bind failure, got %v", err)
	}
	if err := app.Listen(ln.Addr().String()); err == nil || !strings.Contains(err.Error(), "already run") {
		t.Fatalf("second Listen: %v", err)
	}
}

func TestMissingAssembly(t *testing.T) {
	t.Setenv("NESTIX_HANDOFF", "1")
	called := false
	app := New(Module{Providers: []any{func() int { called = true; return 1 }}})
	if err := app.Listen("invalid"); err == nil || !strings.Contains(err.Error(), "assembly") || called {
		t.Fatalf("missing assembly: err=%v called=%v", err, called)
	}
}

func TestCanceledBeforeStart(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := New(Module{}).run(ctx, "invalid"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestApplicationErrorLogger(t *testing.T) {
	a, b := New(Module{}), New(Module{})
	if a.middleware.ErrorLogger != slog.Default() || b.middleware.ErrorLogger != slog.Default() {
		t.Fatal("missing default logger")
	}
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	a.SetErrorLogger(logger)
	if a.middleware.ErrorLogger != logger || b.middleware.ErrorLogger != slog.Default() {
		t.Fatal("logger leaked between apps")
	}
	a.SetErrorLogger(nil)
	if a.middleware.ErrorLogger != nil {
		t.Fatal("logger was not disabled")
	}
}
