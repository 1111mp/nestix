package runtime

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"

	"go.uber.org/fx"
)

type tcpProbe struct {
	addr     string
	cancel   context.CancelFunc
	done     chan struct{}
	returned time.Time
	err      error // read after done
}

func startTCP(t *testing.T, handler http.HandlerFunc, opts ...fx.Option) *tcpProbe {
	t.Helper()
	return startTCPWithOptions(t, handler, DefaultHTTPOptions(), opts...)
}

func startTCPWithOptions(t *testing.T, handler http.HandlerFunc, options HTTPOptions, opts ...fx.Option) *tcpProbe {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	p := &tcpProbe{cancel: cancel, done: make(chan struct{})}
	s := NewHTTPWithOptions("127.0.0.1:0", func() (http.Handler, error) { return handler, nil }, options, opts...)
	go func() { p.err = s.Run(ctx); p.returned = time.Now(); close(p.done) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-p.done:
		case <-time.After(4 * time.Second):
			t.Error("Run still active")
		}
	})
	select {
	case a := <-s.listening:
		p.addr = a.String()
	case <-p.done:
		t.Fatalf("startup: %v", p.err)
	case <-time.After(3 * time.Second):
		t.Fatal("startup timeout")
	}
	return p
}

func (p *tcpProbe) dial(t *testing.T) (net.Conn, *bufio.Reader) {
	t.Helper()
	c, err := net.DialTimeout("tcp", p.addr, 2*time.Second)
	checkTCP(t, err)
	t.Cleanup(func() { c.Close() })
	checkTCP(t, c.SetDeadline(time.Now().Add(20*time.Second)))
	return c, bufio.NewReader(c)
}

func checkTCP(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func sendTCP(t *testing.T, c net.Conn, s string) {
	t.Helper()
	_, err := io.WriteString(c, s)
	checkTCP(t, err)
}

func responseTCP(t *testing.T, r *bufio.Reader, status int) io.ReadCloser {
	t.Helper()
	resp, err := http.ReadResponse(r, nil)
	checkTCP(t, err)
	if resp.StatusCode != status {
		t.Fatalf("got %s, want %d", resp.Status, status)
	}
	return resp.Body
}

func expectTCP(t *testing.T, r *bufio.Reader, status int, want string) {
	t.Helper()
	body := responseTCP(t, r, status)
	defer body.Close()
	b, err := io.ReadAll(body)
	checkTCP(t, err)
	if string(b) != want {
		t.Fatalf("body %q, want %q", b, want)
	}
}

const getTCP = "GET / HTTP/1.1\r\nHost: local\r\n\r\n"

func TestTCPShutdown(t *testing.T) {
	for _, tc := range []struct {
		name   string
		force  bool
		budget time.Duration
	}{
		{"drain", false, 6 * time.Second},
		{"deadline", true, 500 * time.Millisecond},
		{"default", true, fx.DefaultTimeout},
		{"ignore", true, 500 * time.Millisecond},
	} {
		t.Run(tc.name, func(t *testing.T) {
			force, budget := tc.force, tc.budget
			var resource net.Listener
			ignore := tc.name == "ignore"
			var mu sync.Mutex
			var events []string
			record := func(name string) {
				mu.Lock()
				defer mu.Unlock()
				events = append(events, name)
			}
			snapshot := func() []string {
				mu.Lock()
				defer mu.Unlock()
				return slices.Clone(events)
			}
			hooks := fx.Invoke(func(lc fx.Lifecycle) {
				lc.Append(fx.Hook{
					OnStart: func(context.Context) error {
						var err error
						resource, err = net.Listen("tcp", "127.0.0.1:0")
						return err
					},
					OnStop: func(context.Context) error { record("resource"); return resource.Close() },
				})
				lc.Append(fx.StopHook(func() { record("dependent") }))
			})
			release := make(chan struct{})
			unblock := sync.OnceFunc(func() { close(release) })
			defer unblock()
			exited := make(chan error, 1)
			opts := []fx.Option{hooks}
			if tc.name != "default" {
				opts = append(opts, fx.StopTimeout(budget))
			}
			p := startTCP(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/" {
					w.WriteHeader(204)
					return
				}
				defer record("exit")
				if r.Method == "POST" {
					// Keep the body unread so no background read detects Close.
					if err := http.NewResponseController(w).EnableFullDuplex(); err != nil {
						t.Error(err)
						return
					}
				}
				io.WriteString(w, "start")
				w.(http.Flusher).Flush()
				if ignore {
					<-r.Context().Done()
					<-release
					exited <- r.Context().Err()
					return
				}
				select {
				case <-release:
					_, err := io.WriteString(w, "done")
					exited <- err
				case <-r.Context().Done():
					// Simulate a handler unwinding after cancellation.
					time.Sleep(10 * time.Millisecond)
					exited <- r.Context().Err()
				}
			}, opts...)
			defer resource.Close()
			idle, ir := p.dial(t)
			sendTCP(t, idle, getTCP)
			expectTCP(t, ir, 204, "")
			c, r := p.dial(t)
			if tc.name == "deadline" {
				sendTCP(t, c, "POST /work HTTP/1.1\r\nHost: local\r\nContent-Length: 1\r\n\r\n")
			} else {
				sendTCP(t, c, "GET /work HTTP/1.1\r\nHost: local\r\n\r\n")
			}
			body := responseTCP(t, r, 200)
			defer body.Close()
			prefix := make([]byte, 5)
			_, err := io.ReadFull(body, prefix)
			checkTCP(t, err)
			if string(prefix) != "start" {
				t.Fatal(string(prefix))
			}
			start := time.Now()
			p.cancel()
			// Shutdown closes listeners before idle connections.
			checkTCP(t, idle.SetReadDeadline(time.Now().Add(2*time.Second)))
			if _, err := ir.ReadByte(); err != io.EOF {
				t.Fatalf("idle: %v", err)
			}
			if !force {
				// A refused dial may take seconds on Windows. Keep it out
				// of the short-budget cases.
				next, err := net.DialTimeout("tcp", p.addr, 4*time.Second)
				if next != nil {
					next.Close()
				}
				var dialErr *net.OpError
				if !errors.As(err, &dialErr) || dialErr.Timeout() || dialErr.Op != "dial" {
					t.Fatalf("new dial: %v", err)
				}
				t.Logf("idle EOF and new connection rejected at %v: %v", time.Since(start), err)
				if got := snapshot(); len(got) != 0 {
					t.Fatalf("premature cleanup: %v", got)
				}
				unblock()
			}
			tail, readErr := io.ReadAll(body)
			readAt := time.Since(start)
			select {
			case <-p.done:
			case <-time.After(4 * time.Second):
				t.Fatal("Run did not return")
			}
			elapsed := p.returned.Sub(start)
			got := snapshot()
			want := []string{"exit", "dependent", "resource"}
			if force {
				// Forced socket closure does not wait for Handler return.
				got = slices.DeleteFunc(got, func(event string) bool { return event == "exit" })
				want = want[1:]
			}
			if !slices.Equal(got, want) {
				t.Fatalf("at Run return: %v, want %v", got, want)
			}
			for _, addr := range []string{p.addr, resource.Addr().String()} {
				ln, err := net.Listen("tcp", addr)
				checkTCP(t, err)
				checkTCP(t, ln.Close())
			}
			unblock()
			select {
			case err = <-exited:
			case <-time.After(time.Second):
				t.Fatal("handler still active")
			}
			t.Logf("budget=%v, client 200 start%q (%v) at %v, handler=%v, Run=%v, elapsed=%v, order=%v, both ports reusable", budget, tail, readErr, readAt, err, p.err, elapsed, got)
			if force {
				reserve := min(budget/5, time.Second)
				target := budget - reserve
				t.Logf("target=%v, elapsed minus target=%v", target, elapsed-target)
				if readAt < budget-reserve-20*time.Millisecond || elapsed < target-20*time.Millisecond || elapsed > budget+50*time.Millisecond {
					t.Fatal("unexpected shutdown timing")
				}
				if !errors.Is(p.err, context.DeadlineExceeded) || !errors.Is(err, context.Canceled) || !errors.Is(readErr, io.ErrUnexpectedEOF) || len(tail) != 0 {
					t.Fatal("unexpected forced close")
				}
			} else if p.err != nil || err != nil || readErr != nil || string(tail) != "done" {
				t.Fatal("drain failed")
			}
		})
	}
}
