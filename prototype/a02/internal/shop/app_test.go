package shop

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/1111mp/gin-app/prototype/a02/internal/users"
	"go.uber.org/fx"
)

type lookup bool

func (l lookup) Exists(context.Context, string) (bool, error) { return bool(l), nil }

func post(t *testing.T, client *http.Client, url, id string, status int, part string) {
	t.Helper()
	resp, err := client.Post(url+"/orders", "application/json", strings.NewReader(`{"user_id":"`+id+`","quantity":2}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != status || !strings.Contains(string(b), part) {
		t.Fatalf("got %d %s %v", resp.StatusCode, b, err)
	}
}

func TestT03Isolation(t *testing.T) {
	orders := Orders()
	for _, tc := range []struct {
		name   string
		exists bool
		status int
		part   string
	}{
		{"found", true, 201, `"id":"1"`}, {"missing", false, 404, "USER_NOT_FOUND"}, {"independent repository", true, 201, `"id":"1"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			fake := Module{"users", fx.Provide(func() users.Lookup { return lookup(tc.exists) })}
			a, err := Build("invalid-address", orders, fake)
			if err != nil {
				t.Fatal(err)
			}
			srv := httptest.NewServer(a.Handler())
			defer srv.Close()
			post(t, srv.Client(), srv.URL, "u1", tc.status, tc.part)
		})
	}
}

type alpha struct{}
type beta struct{}
type gamma struct{}

func TestT04BuildErrors(t *testing.T) {
	starts := 0
	witness := Module{"witness", fx.Invoke(func(lc fx.Lifecycle) {
		lc.Append(fx.Hook{OnStart: func(context.Context) error { starts++; return nil }})
	})}
	for _, tc := range []struct {
		name string
		mods []Module
		want []string
	}{
		{"missing", []Module{Orders()}, []string{"orders.Module", "orders.Creator", "users.Lookup"}},
		{"duplicate", []Module{Users(), Users()}, []string{"duplicate", "users", "1 and 2"}},
		{"cycle", []Module{
			{"alpha", fx.Options(fx.Provide(func(beta) alpha { return alpha{} }), fx.Invoke(func(alpha) {}))},
			{"beta", fx.Provide(func(alpha) beta { return beta{} })},
		}, []string{"cycle", "shop.alpha", "shop.beta"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, err := Build("127.0.0.1:0", append([]Module{witness}, tc.mods...)...)
			if err == nil || a != nil || starts != 0 {
				t.Fatalf("app=%v starts=%d err=%v", a, starts, err)
			}
			t.Log(err)
			for _, part := range tc.want {
				if !strings.Contains(err.Error(), part) {
					t.Errorf("missing %q", part)
				}
			}
		})
	}
}

func TestT05Rollback(t *testing.T) {
	startErr, stopErr := errors.New("C start failed"), errors.New("B stop failed")
	var events []string
	hook := func(lc fx.Lifecycle, name string, start, stop error) {
		lc.Append(fx.Hook{
			OnStart: func(context.Context) error { events = append(events, "+"+name); return start },
			OnStop:  func(context.Context) error { events = append(events, "-"+name); return stop },
		})
	}
	// Deliberately register in reverse dependency order.
	a, err := Build("127.0.0.1:0",
		Module{"C", fx.Options(fx.Provide(func(lc fx.Lifecycle, _ beta) gamma { hook(lc, "C", startErr, nil); return gamma{} }), fx.Invoke(func(gamma) {}))},
		Module{"B", fx.Provide(func(lc fx.Lifecycle, _ alpha) beta { hook(lc, "B", nil, stopErr); return beta{} })},
		Module{"A", fx.Provide(func(lc fx.Lifecycle) alpha { hook(lc, "A", nil, nil); return alpha{} })},
	)
	if err != nil {
		t.Fatal(err)
	}
	err = a.Run(t.Context())
	if !errors.Is(err, startErr) || !errors.Is(err, stopErr) || !slices.Equal(events, []string{"+A", "+B", "+C", "-B", "-A"}) {
		t.Fatalf("%v %v", events, err)
	}
}

func TestRun(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	app, err := Build("127.0.0.1:0", Orders(), Catalog(), Users())
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- app.Run(ctx) }()
	select {
	case addr := <-app.listening:
		client := &http.Client{Timeout: 3 * time.Second}
		post(t, client, "http://"+addr.String(), "u1", 201, `"id":"1"`)
		post(t, client, "http://"+addr.String(), "missing", 404, "USER_NOT_FOUND")
	case err := <-done:
		t.Fatalf("early exit: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestListenFailureRollsBack(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	var events []string
	app, err := Build(ln.Addr().String(), Module{"resource", fx.Invoke(func(lc fx.Lifecycle) {
		lc.Append(fx.Hook{
			OnStart: func(context.Context) error { events = append(events, "open"); return nil },
			OnStop:  func(context.Context) error { events = append(events, "close"); return nil },
		})
	})})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	if err := app.Run(ctx); err == nil || !strings.Contains(err.Error(), "listen") || !slices.Equal(events, []string{"open", "close"}) {
		t.Fatalf("events=%v err=%v", events, err)
	}
}

// A shutdown request during startup must not cancel the cleanup context.
func TestCancelDuringStart(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	stopped := false
	app, err := Build("127.0.0.1:0", Module{"resource", fx.Invoke(func(lc fx.Lifecycle) {
		lc.Append(fx.Hook{
			OnStart: func(context.Context) error { cancel(); return nil },
			OnStop:  func(stop context.Context) error { stopped = true; return stop.Err() },
		})
	})})
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Run(ctx); err != nil || !stopped {
		t.Fatalf("stopped=%t err=%v", stopped, err)
	}
}
