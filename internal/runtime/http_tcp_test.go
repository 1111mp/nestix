//go:build t50

package runtime

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"go.uber.org/fx"
)

// These characterize b6cdc0e, including its known failure on forced shutdown.
// Keep the real-time waits and the counterexample out of the default suite.
const pauseTCP = 6 * time.Second

type tcpProbe struct {
	addr   string
	cancel context.CancelFunc
	done   chan struct{}
	err    error // read after done
}

func startTCP(t *testing.T, handler http.HandlerFunc, opts ...fx.Option) *tcpProbe {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	p := &tcpProbe{cancel: cancel, done: make(chan struct{})}
	s := New("127.0.0.1:0", handler, opts...)
	go func() { p.err = s.Run(ctx); close(p.done) }()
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

func TestTCPTimeouts(t *testing.T) {
	t.Run("header", func(t *testing.T) {
		t.Parallel()
		var hits atomic.Int32
		p := startTCP(t, func(http.ResponseWriter, *http.Request) { hits.Add(1) })
		c, r := p.dial(t)
		start := time.Now()
		sendTCP(t, c, "GET / HTTP/1.1\r\nHost: loc")
		_, err := r.ReadByte()
		d := time.Since(start)
		t.Logf("partial header: %v after %v, handler calls=%d", err, d, hits.Load())
		if !errors.Is(err, io.EOF) || d < 4500*time.Millisecond || d > 8*time.Second || hits.Load() != 0 {
			t.Fatal("unexpected header timeout")
		}
	})
	for _, size := range []int{2, 1 << 20} {
		t.Run(fmt.Sprintf("body-%d", size), func(t *testing.T) {
			t.Parallel()
			p := startTCP(t, func(w http.ResponseWriter, r *http.Request) {
				n, err := io.Copy(io.Discard, r.Body)
				if err != nil {
					http.Error(w, err.Error(), 400)
					return
				}
				fmt.Fprint(w, n)
			})
			c, r := p.dial(t)
			start := time.Now()
			sendTCP(t, c, fmt.Sprintf("POST / HTTP/1.1\r\nHost: local\r\nContent-Length: %d\r\nExpect: 100-continue\r\n\r\n", size))
			expectTCP(t, r, 100, "")
			parts := 2
			if size > 2 {
				parts = 4
			}
			chunk := string(bytes.Repeat([]byte("a"), size/parts))
			for i := 0; i < parts; i++ {
				if i > 0 {
					time.Sleep(pauseTCP / time.Duration(parts-1))
				}
				sendTCP(t, c, chunk)
			}
			expectTCP(t, r, 200, fmt.Sprint(size))
			t.Logf("100 -> 200, %d bytes in %d parts, %v", size, parts, time.Since(start))
		})
	}
	t.Run("idle", func(t *testing.T) {
		t.Parallel()
		p := startTCP(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })
		c, r := p.dial(t)
		sendTCP(t, c, getTCP)
		expectTCP(t, r, 204, "")
		start := time.Now()
		time.Sleep(pauseTCP)
		sendTCP(t, c, getTCP)
		expectTCP(t, r, 204, "")
		t.Logf("204 -> 204 on same connection after %v", time.Since(start))
	})
	t.Run("slow-reader", func(t *testing.T) {
		t.Parallel()
		const size = 16 << 20
		finished := make(chan error, 1)
		p := startTCP(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Length", fmt.Sprint(size))
			w.(http.Flusher).Flush()
			_, err := io.Copy(w, bytes.NewReader(make([]byte, size)))
			finished <- err
		})
		c, r := p.dial(t)
		checkTCP(t, c.(*net.TCPConn).SetReadBuffer(64<<10))
		sendTCP(t, c, getTCP)
		body := responseTCP(t, r, 200)
		defer body.Close()
		start := time.Now()
		select {
		case err := <-finished:
			t.Fatalf("no sustained backpressure: %v", err)
		case <-time.After(pauseTCP):
		}
		n, err := io.Copy(io.Discard, body)
		checkTCP(t, err)
		if n != size {
			t.Fatalf("received %d bytes", n)
		}
		select {
		case err := <-finished:
			checkTCP(t, err)
		case <-time.After(time.Second):
			t.Fatal("write still pending")
		}
		t.Logf("200, write pending at 6s, received %d bytes in %v", n, time.Since(start))
	})
	t.Run("stream", func(t *testing.T) {
		t.Parallel()
		p := startTCP(t, func(w http.ResponseWriter, r *http.Request) {
			for i := 0; i < 4; i++ {
				if i > 0 {
					select {
					case <-r.Context().Done():
						return
					case <-time.After(pauseTCP / 3):
					}
				}
				fmt.Fprintln(w, i)
				w.(http.Flusher).Flush()
			}
		})
		c, r := p.dial(t)
		start := time.Now()
		sendTCP(t, c, getTCP)
		body := responseTCP(t, r, 200)
		defer body.Close()
		lines := bufio.NewReader(body)
		for i := 0; i < 4; i++ {
			line, err := lines.ReadString('\n')
			checkTCP(t, err)
			if line != fmt.Sprintln(i) {
				t.Fatalf("chunk %q", line)
			}
			t.Logf("200, chunk %d at %v", i, time.Since(start))
		}
		if _, err := lines.ReadByte(); err != io.EOF {
			t.Fatalf("end of stream: %v", err)
		}
	})
}

func TestTCPShutdown(t *testing.T) {
	for _, tc := range []struct {
		name   string
		force  bool
		budget time.Duration
	}{
		{"drain", false, 3 * time.Second},
		{"deadline", true, 500 * time.Millisecond},
		{"default", true, fx.DefaultTimeout},
	} {
		t.Run(tc.name, func(t *testing.T) {
			force, budget := tc.force, tc.budget
			var resource net.Listener
			var stopped atomic.Bool
			hooks := fx.Invoke(func(lc fx.Lifecycle) {
				lc.Append(fx.Hook{
					OnStart: func(context.Context) error {
						var err error
						resource, err = net.Listen("tcp", "127.0.0.1:0")
						return err
					},
					OnStop: func(context.Context) error { stopped.Store(true); return resource.Close() },
				})
			})
			release := make(chan struct{})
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
				io.WriteString(w, "start")
				w.(http.Flusher).Flush()
				select {
				case <-release:
					_, err := io.WriteString(w, "done")
					exited <- err
				case <-r.Context().Done():
					exited <- r.Context().Err()
				}
			}, opts...)
			defer resource.Close()
			idle, ir := p.dial(t)
			sendTCP(t, idle, getTCP)
			expectTCP(t, ir, 204, "")
			c, r := p.dial(t)
			sendTCP(t, c, "GET /work HTTP/1.1\r\nHost: local\r\n\r\n")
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
			next, err := net.DialTimeout("tcp", p.addr, time.Second)
			if next != nil {
				next.Close()
			}
			if !errors.Is(err, syscall.ECONNREFUSED) {
				t.Fatalf("new dial: %v", err)
			}
			t.Logf("idle EOF and new connection refused at %v", time.Since(start))
			if stopped.Load() {
				t.Fatal("resource closed while request active")
			}
			select {
			case <-p.done:
				t.Fatal("premature stop")
			default:
			}
			if !force {
				close(release)
			}
			tail, readErr := io.ReadAll(body)
			readAt := time.Since(start)
			select {
			case <-p.done:
			case <-time.After(4 * time.Second):
				t.Fatal("Run did not return")
			}
			select {
			case err = <-exited:
			case <-time.After(time.Second):
				t.Fatal("handler still active")
			}
			t.Logf("budget=%v, client 200 start%q (%v) at %v, handler=%v, Run=%v, elapsed=%v", budget, tail, readErr, readAt, err, p.err, time.Since(start))
			if force {
				if readAt < budget-50*time.Millisecond || !errors.Is(p.err, context.DeadlineExceeded) || !errors.Is(err, context.Canceled) || !errors.Is(readErr, io.ErrUnexpectedEOF) || len(tail) != 0 {
					t.Fatal("unexpected forced close")
				}
			} else if p.err != nil || err != nil || readErr != nil || string(tail) != "done" {
				t.Fatal("drain failed")
			}
			ln, err := net.Listen("tcp", p.addr)
			checkTCP(t, err)
			ln.Close()
			again, err := net.Listen("tcp", resource.Addr().String())
			if again != nil {
				again.Close()
			}
			t.Logf("HTTP port reusable, Fx OnStop=%t, resource rebind=%v", stopped.Load(), err)
			// Known defect: Fx checks ctx.Err() before running the next hook.
			if force {
				if stopped.Load() || !errors.Is(err, syscall.EADDRINUSE) {
					t.Fatal("deadline behavior changed; revisit T50")
				}
			} else if !stopped.Load() || err != nil {
				t.Fatal("resource not released")
			}
		})
	}
}
