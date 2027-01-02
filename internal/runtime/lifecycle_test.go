package runtime

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.uber.org/fx"
)

func lifecycleTestContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func TestInitWithoutListener(t *testing.T) {
	var events []string
	var calls int
	s := New("invalid", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		io.WriteString(w, "ready")
	}), resources(&events, nil, nil))
	if _, err := s.Handler(); !errors.Is(err, ErrNotInitialized) {
		t.Fatal(err)
	}
	if len(events) != 0 {
		t.Fatal("New started resources")
	}
	for range 2 {
		if err := s.Init(lifecycleTestContext(t)); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case <-s.listening:
		t.Fatal("Init opened a listener")
	default:
	}
	if !slices.Equal(events, []string{"+A", "+B", "+C", "+D"}) {
		t.Fatal(events)
	}
	h, err := s.Handler()
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if w.Code != 200 || w.Body.String() != "ready" {
		t.Fatal(w.Code, w.Body.String())
	}
	for range 2 {
		if err := s.Close(lifecycleTestContext(t)); err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(events, []string{"+A", "+B", "+C", "+D", "-D", "-C", "-B", "-A"}) {
		t.Fatal(events)
	}
	if _, err := s.Handler(); !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
	if err := s.Init(lifecycleTestContext(t)); !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}

}

func TestInitConcurrentWaiters(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	unblock := sync.OnceFunc(func() { close(release) })
	defer unblock()
	var starts, stops atomic.Int32
	s := New("invalid", http.NotFoundHandler(), fx.Invoke(func(lc fx.Lifecycle) {
		lc.Append(fx.Hook{
			OnStart: func(ctx context.Context) error {
				starts.Add(1)
				close(entered)
				select {
				case <-release:
					return nil
				case <-ctx.Done():
					return ctx.Err()
				}
			},
			OnStop: func(context.Context) error { stops.Add(1); return nil },
		})
	}))
	ctx := lifecycleTestContext(t)
	done := make(chan error, 17)
	go func() { done <- s.Init(ctx) }()
	select {
	case <-entered:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if _, err := s.Handler(); !errors.Is(err, ErrNotInitialized) {
		t.Fatal(err)
	}
	waiter, cancel := context.WithCancel(ctx)
	cancel()
	if err := s.Init(waiter); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	for range 16 {
		go func() { done <- s.Init(ctx) }()
	}
	unblock()
	for range 17 {
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	if err := s.Close(ctx); err != nil {
		t.Fatal(err)
	}
	if starts.Load() != 1 || stops.Load() != 1 {
		t.Fatal(starts.Load(), stops.Load())
	}
}

func TestCloseDuringInitRollsBack(t *testing.T) {
	entered := make(chan struct{})
	var stops atomic.Int32
	stopState := make(chan error, 1)
	s := New("127.0.0.1:0", http.NotFoundHandler(), fx.Invoke(func(lc fx.Lifecycle) {
		lc.Append(fx.Hook{
			OnStart: func(context.Context) error { return nil },
			OnStop:  func(ctx context.Context) error { stops.Add(1); stopState <- ctx.Err(); return nil },
		})
		lc.Append(fx.StartHook(func(ctx context.Context) error { close(entered); <-ctx.Done(); return ctx.Err() }))
	}))
	ctx := lifecycleTestContext(t)
	initDone := make(chan error, 1)
	go func() { initDone <- s.Init(ctx) }()
	select {
	case <-entered:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if err := s.Close(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-initDone; !errors.Is(err, ErrClosed) || !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if stops.Load() != 1 {
		t.Fatal(stops.Load())
	}
	if err := <-stopState; err != nil {
		t.Fatal("rollback context was cancelled", err)
	}
	select {
	case <-s.listening:
		t.Fatal("closed app opened a listener")
	default:
	}
	if err := s.Run(ctx); !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
}

func TestCloseWaiterDoesNotAbandonDrain(t *testing.T) {
	release := make(chan struct{})
	unblock := sync.OnceFunc(func() { close(release) })
	defer unblock()
	var stops atomic.Int32
	s := New("127.0.0.1:0", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.(http.Flusher).Flush()
		<-release
		io.WriteString(w, "finished")
	}), fx.Invoke(func(lc fx.Lifecycle) { lc.Append(fx.StopHook(func() { stops.Add(1) })) }))
	ctx := lifecycleTestContext(t)
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	t.Cleanup(func() {
		c, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		s.Close(c)
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-c.Done():
			t.Error(c.Err())
		}
	})
	var addr string
	select {
	case a := <-s.listening:
		addr = a.String()
	case err := <-done:
		t.Fatal(err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	client := http.Client{Timeout: 3 * time.Second}
	response, err := client.Get("http://" + addr)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	waiter, cancel := context.WithCancel(ctx)
	cancel()
	if err := s.Close(waiter); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if stops.Load() != 0 {
		t.Fatal("provider stopped before the handler")
	}
	unblock()
	if err := s.Close(ctx); err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(response.Body)
	if err != nil || stops.Load() != 1 || string(body) != "finished" {
		t.Fatal(err, stops.Load(), string(body))
	}
}

func TestHandlerPreservesCallerRequestAndCancellation(t *testing.T) {
	type key struct{}
	parent, cancel := context.WithCancel(context.WithValue(lifecycleTestContext(t), key{}, "caller"))
	defer cancel()
	request := httptest.NewRequestWithContext(parent, "GET", "/", nil)
	entered, done := make(chan struct{}), make(chan struct{})
	var handlerErr error
	s := New("invalid", http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		if r != request || r.Context() != parent || r.Context().Value(key{}) != "caller" {
			t.Error("handler request or context was replaced")
		}
		close(entered)
		<-r.Context().Done()
		handlerErr = r.Context().Err()
	}))
	if err := s.Init(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close(context.Background()) })
	h, err := s.Handler()
	if err != nil {
		t.Fatal(err)
	}
	go func() { defer close(done); h.ServeHTTP(httptest.NewRecorder(), request) }()
	select {
	case <-entered:
	case <-parent.Done():
		t.Fatal(parent.Err())
	}
	cancel()
	<-done
	if !errors.Is(handlerErr, context.Canceled) {
		t.Fatal(handlerErr)
	}
	if err := s.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestExternalServerOwnerDrainsBeforeClose(t *testing.T) {
	release := make(chan struct{})
	unblock := sync.OnceFunc(func() { close(release) })
	defer unblock()
	exited := make(chan struct{})
	var stopped atomic.Bool
	s := New("invalid", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		defer close(exited)
		w.(http.Flusher).Flush()
		<-release
		io.WriteString(w, "finished")
	}), fx.Invoke(func(lc fx.Lifecycle) {
		lc.Append(fx.StopHook(func() {
			select {
			case <-exited:
			default:
				t.Error("resources stopped before external server drain")
			}
			stopped.Store(true)
		}))
	}))
	if err := s.Init(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close(context.Background()) })
	h, err := s.Handler()
	if err != nil {
		t.Fatal(err)
	}
	external := httptest.NewServer(h)
	t.Cleanup(external.Close)
	response, err := external.Client().Get(external.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	drained := make(chan struct{})
	go func() { external.Close(); close(drained) }()
	if stopped.Load() {
		t.Fatal("external server shutdown stopped app resources")
	}
	unblock()
	body, err := io.ReadAll(response.Body)
	if err != nil || string(body) != "finished" {
		t.Fatal(err, string(body))
	}
	select {
	case <-drained:
	case <-time.After(3 * time.Second):
		t.Fatal("external server did not drain")
	}
	if err := s.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !stopped.Load() {
		t.Fatal("resources not stopped")
	}
}

func TestLifecycleHookCannotWaitForOwnClose(t *testing.T) {
	for _, phase := range []string{"start", "stop"} {
		t.Run(phase, func(t *testing.T) {
			var s *Server
			s = New("invalid", http.NotFoundHandler(), fx.Invoke(func(lc fx.Lifecycle) {
				closeSelf := func(ctx context.Context) error { return s.Close(ctx) }
				if phase == "start" {
					lc.Append(fx.StartHook(closeSelf))
				} else {
					lc.Append(fx.StopHook(closeSelf))
				}
			}))
			ctx := lifecycleTestContext(t)
			err := s.Init(ctx)
			if phase == "stop" {
				if err != nil {
					t.Fatal(err)
				}
				err = s.Close(ctx)
			}
			if err == nil || !strings.Contains(err.Error(), "lifecycle hook") {
				t.Fatal(err)
			}
		})
	}
}

func TestInitThenRunSharesGraph(t *testing.T) {
	var starts, stops atomic.Int32
	s := New("127.0.0.1:0", http.NotFoundHandler(), fx.Invoke(func(lc fx.Lifecycle) {
		lc.Append(fx.Hook{OnStart: func(context.Context) error { starts.Add(1); return nil },
			OnStop: func(context.Context) error { stops.Add(1); return nil }})
	}))
	ctx := lifecycleTestContext(t)
	if err := s.Init(ctx); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	select {
	case <-s.listening:
	case err := <-done:
		t.Fatalf("before listen: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if err := s.Close(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if starts.Load() != 1 || stops.Load() != 1 {
		t.Fatal(starts.Load(), stops.Load())
	}
}

func TestInitParentDeadlinePreservesRollbackBudget(t *testing.T) {
	for _, budget := range []time.Duration{fx.DefaultTimeout, 150 * time.Millisecond} {
		t.Run(budget.String(), func(t *testing.T) {
			stopState := make(chan error, 1)
			ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
			defer cancel()
			parentDeadline, _ := ctx.Deadline()
			s := New("invalid", http.NotFoundHandler(), fx.StopTimeout(budget), fx.Invoke(func(lc fx.Lifecycle) {
				lc.Append(fx.Hook{OnStart: func(context.Context) error { return nil }, OnStop: func(ctx context.Context) error {
					deadline, ok := ctx.Deadline()
					if !ok || !deadline.Equal(parentDeadline.Add(budget)) {
						t.Error("rollback reserve lost", deadline)
					}
					stopState <- ctx.Err()
					return nil
				}})
				lc.Append(fx.StartHook(func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }))
			}))
			if err := s.Init(ctx); !errors.Is(err, context.DeadlineExceeded) {
				t.Fatal(err)
			}
			select {
			case err := <-stopState:
				if err != nil {
					t.Fatal("rollback inherited an expired deadline", err)
				}
			default:
				t.Fatal("Init returned before rollback")
			}
		})
	}
}

func TestCloseRacingListenerStartup(t *testing.T) {
	ctx := lifecycleTestContext(t)
	for range 20 {
		s := New("127.0.0.1:0", http.NotFoundHandler())
		if err := s.Init(ctx); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- s.Run(ctx) }()
		if err := s.Close(ctx); err != nil {
			t.Fatal(err)
		}
		select {
		case err := <-done:
			if err != nil && !errors.Is(err, ErrClosed) && !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
		select {
		case addr := <-s.listening:
			listener, err := net.Listen("tcp", addr.String())
			if err != nil {
				t.Fatal("listener survived Close", err)
			}
			listener.Close()
		default:
		}
	}
}
