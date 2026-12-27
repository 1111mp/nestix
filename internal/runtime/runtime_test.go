package runtime

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/1111mp/nestix/internal/launch"
	"go.uber.org/fx"
)

type resourceA struct{}
type resourceB struct{}

// Register dependents first. Construction determines lifecycle ordering.
func resources(events *[]string, startErr, stopErr error) fx.Option {
	hook := func(lc fx.Lifecycle, name string, start, stop error) {
		lc.Append(fx.Hook{
			OnStart: func(context.Context) error {
				*events = append(*events, "+"+name)
				return start
			},
			OnStop: func(ctx context.Context) error {
				*events = append(*events, "-"+name)
				return errors.Join(stop, ctx.Err())
			},
		})
	}
	return fx.Options(
		fx.Invoke(func(lc fx.Lifecycle, _ resourceB) {
			hook(lc, "C", startErr, nil)
			hook(lc, "D", nil, nil)
		}),
		fx.Provide(func(lc fx.Lifecycle, _ resourceA) resourceB {
			hook(lc, "B", nil, stopErr)
			return resourceB{}
		}),
		fx.Provide(func(lc fx.Lifecycle) resourceA {
			hook(lc, "A", nil, nil)
			return resourceA{}
		}),
	)
}

func TestRun(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	var events []string
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "ready") })
	s := New("127.0.0.1:0", handler, resources(&events, nil, nil))
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	var addr net.Addr
	select {
	case addr = <-s.listening:
	case err := <-done:
		t.Fatalf("exited before listening: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	client := http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get("http://" + addr.String())
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil || resp.StatusCode != 200 || string(body) != "ready" {
		t.Fatalf("HTTP %d %s %v", resp.StatusCode, body, err)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("shutdown timed out")
	}
	if !slices.Equal(events, []string{"+A", "+B", "+C", "+D", "-D", "-C", "-B", "-A"}) {
		t.Fatal(events)
	}
	ln, err := net.Listen("tcp", addr.String())
	if err != nil {
		t.Fatalf("listener not released: %v", err)
	}
	ln.Close()
	t.Logf("HTTP %d %s, %v", resp.StatusCode, body, events)
}

func TestRollback(t *testing.T) {
	var events []string
	startErr, stopErr := errors.New("C start failed"), errors.New("B stop failed")
	s := New("127.0.0.1:0", http.NotFoundHandler(), resources(&events, startErr, stopErr))
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	err := s.Run(ctx)
	if !errors.Is(err, startErr) || !errors.Is(err, stopErr) || !slices.Equal(events, []string{"+A", "+B", "+C", "-B", "-A"}) {
		t.Fatalf("%v: %v", events, err)
	}
	t.Log(events, err)
}

func TestListenFailureRollsBack(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	var events []string
	s := New(ln.Addr().String(), http.NotFoundHandler(), resources(&events, nil, nil))
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	err = s.Run(ctx)
	var op *net.OpError
	if !errors.As(err, &op) || !slices.Equal(events, []string{"+A", "+B", "+C", "+D", "-D", "-C", "-B", "-A"}) {
		t.Fatalf("%v: %v", events, err)
	}
}

func TestCancelDuringStart(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	stops := 0
	s := New("127.0.0.1:0", http.NotFoundHandler(), fx.Invoke(func(lc fx.Lifecycle) {
		lc.Append(fx.Hook{
			OnStart: func(context.Context) error { cancel(); return nil },
			OnStop:  func(stop context.Context) error { stops++; return stop.Err() },
		})
	}))
	if err := s.Run(ctx); err != nil || stops != 1 {
		t.Fatalf("stops=%d err=%v", stops, err)
	}
}

func TestStartTimeoutRollsBack(t *testing.T) {
	stopped := make(chan error, 1)
	s := New("127.0.0.1:0", http.NotFoundHandler(), fx.StartTimeout(50*time.Millisecond), fx.Invoke(func(lc fx.Lifecycle) {
		lc.Append(fx.Hook{
			OnStart: func(context.Context) error { return nil },
			OnStop:  func(ctx context.Context) error { stopped <- ctx.Err(); return nil },
		})
		lc.Append(fx.StartHook(func(ctx context.Context) error {
			<-ctx.Done()
			return ctx.Err()
		}))
	}))
	if err := s.Run(t.Context()); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	select {
	case err := <-stopped:
		if err != nil {
			t.Fatal(err)
		}
	default:
		t.Fatal("first resource was not released before Run returned")
	}
}

type devHandler struct{ http.Handler }

func (devHandler) DevLog() *launch.Development { return &launch.Development{} }

func TestDevShutdownClosesPreconnectAndDrainsRequest(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	release := make(chan struct{}, 1)
	defer close(release)
	s := New("127.0.0.1:0", devHandler{http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.(http.Flusher).Flush()
		select {
		case <-release:
			io.WriteString(w, "finished")
		case <-r.Context().Done():
		}
	})})
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	var addr string
	select {
	case a := <-s.listening:
		addr = a.String()
	case err := <-done:
		t.Fatalf("exited before listening: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("listener timeout")
	}
	// Dial first so the subsequent request also confirms Serve accepted the spare.
	spare, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer spare.Close()
	client := http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{}}
	resp, err := client.Get("http://" + addr)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	cancel()
	if err := spare.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := spare.Read(make([]byte, 1)); err == nil || errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("expected preconnect to close promptly, got %v", err)
	}
	release <- struct{}{}
	body, err := io.ReadAll(resp.Body)
	if err != nil || string(body) != "finished" {
		t.Fatalf("active request: %q, %v", body, err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("shutdown timeout")
	}
}
