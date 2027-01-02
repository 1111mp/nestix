package runtime

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/fx"
)

// Compare the lifecycle runner with caller-owned Gin + net/http shutdown.
type parityServer struct {
	addr     string
	shutdown <-chan struct{}
	close    func() error
	stopped  <-chan struct{}
	finish   func()
}

func startParityServer(t *testing.T, kind string, h http.Handler, budget time.Duration, expectedExit <-chan struct{}) parityServer {
	t.Helper()
	shutting := make(chan struct{})
	stopped := make(chan struct{})
	markStopped := func() {
		if expectedExit != nil {
			select {
			case <-expectedExit:
			default:
				t.Error("resource cleanup preceded handler return")
			}
		}
		close(stopped)
	}
	if kind == "Gin" {
		base, cancel := context.WithCancel(context.Background())
		server := &http.Server{Handler: h, BaseContext: func(net.Listener) context.Context { return base }}
		server.RegisterOnShutdown(func() { close(shutting) })
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		served := make(chan struct{})
		go func() { defer close(served); server.Serve(ln) }()
		closeServer := sync.OnceValue(func() error {
			ctx, end := context.WithTimeout(context.Background(), budget)
			defer end()
			err := server.Shutdown(ctx)
			if err != nil {
				cancel()
				err = errors.Join(err, server.Close())
			}
			cancel()
			<-served
			markStopped()
			return err
		})
		t.Cleanup(func() { closeServer() })
		return parityServer{ln.Addr().String(), shutting, closeServer, stopped, func() {}}
	}
	ctx, cancel := context.WithCancel(t.Context())
	options := DefaultHTTPOptions()
	if kind == "NestixConfigured" {
		options = HTTPOptions{ReadHeaderTimeout: time.Second, ReadTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second, IdleTimeout: 100 * time.Millisecond, MaxHeaderBytes: 64 << 10}
	}
	s := NewHTTPWithOptions("127.0.0.1:0", func() (http.Handler, error) { return h, nil }, options, fx.StopTimeout(budget), fx.Invoke(func(lc fx.Lifecycle) { lc.Append(fx.StopHook(func() { markStopped() })) }))
	if err := s.Init(ctx); err != nil {
		t.Fatal(err)
	}
	s.http.RegisterOnShutdown(func() { close(shutting) })
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	var addr string
	select {
	case a := <-s.listening:
		addr = a.String()
	case err := <-done:
		t.Fatal(err)
	case <-time.After(3 * time.Second):
		t.Fatal("listen timeout")
	}
	closeServer := sync.OnceValue(func() error {
		c, end := context.WithTimeout(context.Background(), 3*time.Second)
		defer end()
		return s.Close(c)
	})
	finish := sync.OnceFunc(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil && !errors.Is(err, context.DeadlineExceeded) {
				t.Error(err)
			}
		case <-time.After(3 * time.Second):
			t.Error("Run still active")
		}
	})
	t.Cleanup(func() { closeServer(); finish() })
	return parityServer{addr, shutting, closeServer, stopped, finish}
}

func parityAwait(t *testing.T, ch <-chan struct{}) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(3 * time.Second):
		t.Fatal("synchronization timeout")
	}
}

func TestServerShutdownParity(t *testing.T) {
	for _, kind := range []string{"Gin", "Nestix", "NestixConfigured"} {
		for _, scenario := range []string{"Graceful", "Deadline", "UnreadBody"} {
			force := scenario != "Graceful"
			name := scenario
			t.Run(kind+"/"+name, func(t *testing.T) {
				release := make(chan struct{})
				unblock := sync.OnceFunc(func() { close(release) })
				defer unblock()
				entered := make(chan struct{})
				exited := make(chan struct{})
				canceled := make(chan struct{})
				router := gin.New()
				router.GET("/", func(c *gin.Context) { c.Status(204) })
				router.Any("/work", func(c *gin.Context) {
					if c.Request.Method == "POST" {
						if err := http.NewResponseController(c.Writer).EnableFullDuplex(); err != nil {
							t.Error(err)
							return
						}
					}
					defer close(exited)
					io.WriteString(c.Writer, "start")
					c.Writer.Flush()
					close(entered)
					if force {
						<-c.Request.Context().Done()
						close(canceled)
						<-release
						return
					}
					select {
					case <-release:
						io.WriteString(c.Writer, "done")
					case <-c.Request.Context().Done():
						close(canceled)
					}
				})
				budget := 2 * time.Second
				if force {
					budget = 200 * time.Millisecond
				}
				expectedExit := (<-chan struct{})(nil)
				if !force {
					expectedExit = exited
				}
				p := startParityServer(t, kind, router, budget, expectedExit)
				dial := func() (net.Conn, *bufio.Reader) {
					c, err := net.DialTimeout("tcp", p.addr, time.Second)
					if err != nil {
						t.Fatal(err)
					}
					t.Cleanup(func() { c.Close() })
					c.SetDeadline(time.Now().Add(4 * time.Second))
					return c, bufio.NewReader(c)
				}
				idle, ir := dial()
				sendTCP(t, idle, getTCP)
				expectTCP(t, ir, 204, "")
				c, r := dial()
				if scenario == "UnreadBody" {
					sendTCP(t, c, "POST /work HTTP/1.1\r\nHost: local\r\nContent-Length: 1\r\n\r\n")
				} else {
					sendTCP(t, c, "GET /work HTTP/1.1\r\nHost: local\r\n\r\n")
				}
				body := responseTCP(t, r, 200)
				defer body.Close()
				prefix := make([]byte, 5)
				if _, err := io.ReadFull(body, prefix); err != nil || string(prefix) != "start" {
					t.Fatalf("prefix %q %v", prefix, err)
				}
				parityAwait(t, entered)
				result := make(chan error, 1)
				go func() { result <- p.close() }()
				parityAwait(t, p.shutdown)
				if _, err := ir.ReadByte(); err != io.EOF {
					t.Fatalf("idle connection: %v", err)
				}
				next, err := net.DialTimeout("tcp", p.addr, time.Second)
				if next != nil {
					next.Close()
				}
				if err == nil {
					t.Fatal("new connection accepted")
				}
				select {
				case <-p.stopped:
					t.Fatal("resources stopped before request drain")
				default:
				}
				if !force {
					unblock()
				}
				tail, readErr := io.ReadAll(body)
				var closeErr error
				select {
				case closeErr = <-result:
				case <-time.After(3 * time.Second):
					t.Fatal("close timeout")
				}
				parityAwait(t, p.stopped)
				if force {
					if !errors.Is(closeErr, context.DeadlineExceeded) || !errors.Is(readErr, io.ErrUnexpectedEOF) {
						t.Fatalf("forced close: %v, read: %v", closeErr, readErr)
					}
					parityAwait(t, canceled)
					select {
					case <-exited:
						t.Fatal("handler should demonstrate incomplete cooperative cleanup")
					default:
					}
					t.Log("deadline returned; connection closed; cancellation propagated; handler intentionally still unwinding")
					unblock()
				} else {
					if closeErr != nil || readErr != nil || string(tail) != "done" {
						t.Fatalf("graceful: %v %v %q", closeErr, readErr, tail)
					}
					select {
					case <-canceled:
						t.Fatal("graceful request was canceled")
					default:
					}
					t.Log("active response completed; idle connection closed; new dial refused; resources stopped after handler")
				}
				parityAwait(t, exited)
				p.finish()
				rebound, err := net.Listen("tcp", p.addr)
				if err != nil {
					t.Fatalf("port not reusable: %v", err)
				}
				rebound.Close()
			})
		}
	}
}

func TestServerTransportOptions(t *testing.T) {
	const limit = 80 * time.Millisecond
	awaitError := func(t *testing.T, ch <-chan error) error {
		t.Helper()
		select {
		case err := <-ch:
			return err
		case <-time.After(3 * time.Second):
			t.Fatal("operation did not finish")
			return nil
		}
	}
	timeout := func(t *testing.T, err error) {
		t.Helper()
		var e net.Error
		if !errors.As(err, &e) || !e.Timeout() {
			t.Fatalf("expected timeout, got %v", err)
		}
	}
	for _, inherit := range []bool{false, true} {
		name := "header"
		if inherit {
			name = "header-inherit"
		}
		t.Run(name, func(t *testing.T) {
			var hits atomic.Int32
			options := DefaultHTTPOptions()
			options.ReadHeaderTimeout = limit
			if inherit {
				options.ReadHeaderTimeout = 0
				options.ReadTimeout = limit
			}
			p := startTCPWithOptions(t, func(w http.ResponseWriter, _ *http.Request) { hits.Add(1); w.WriteHeader(204) }, options)
			c, r := p.dial(t)
			c.SetReadDeadline(time.Now().Add(3 * time.Second))
			sendTCP(t, c, "GET / HTTP/1.1\r\nHost: loc")
			if _, err := r.ReadByte(); err == nil {
				t.Fatal("header not terminated")
			} else {
				var e net.Error
				if errors.As(err, &e) && e.Timeout() {
					t.Fatal("client deadline instead of server timeout", err)
				}
			}
			if hits.Load() != 0 {
				t.Fatal("partial headers reached handler")
			}
		})
	}
	t.Run("header-disabled", func(t *testing.T) {
		options := DefaultHTTPOptions()
		options.ReadHeaderTimeout = -1
		p := startTCPWithOptions(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) }, options)
		c, r := p.dial(t)
		sendTCP(t, c, "GET / HTTP/1.1\r\nHost: loc")
		c.SetReadDeadline(time.Now().Add(2 * limit))
		_, err := r.ReadByte()
		timeout(t, err)
		c.SetReadDeadline(time.Now().Add(3 * time.Second))
		sendTCP(t, c, "al\r\n\r\n")
		expectTCP(t, r, 204, "")
	})
	t.Run("body", func(t *testing.T) {
		options := DefaultHTTPOptions()
		options.ReadTimeout = limit
		finished := make(chan error, 1)
		p := startTCPWithOptions(t, func(w http.ResponseWriter, r *http.Request) {
			_, err := io.Copy(io.Discard, r.Body)
			finished <- err
			w.WriteHeader(204)
		}, options)
		c, _ := p.dial(t)
		sendTCP(t, c, "POST / HTTP/1.1\r\nHost: local\r\nContent-Length: 2\r\n\r\na")
		timeout(t, awaitError(t, finished))
	})
	t.Run("body-not-header-deadline", func(t *testing.T) {
		options := DefaultHTTPOptions()
		options.ReadHeaderTimeout = limit
		finished := make(chan error, 1)
		p := startTCPWithOptions(t, func(w http.ResponseWriter, r *http.Request) {
			_, err := io.Copy(io.Discard, r.Body)
			finished <- err
			w.WriteHeader(204)
		}, options)
		c, r := p.dial(t)
		sendTCP(t, c, "POST / HTTP/1.1\r\nHost: local\r\nContent-Length: 2\r\n\r\na")
		select {
		case err := <-finished:
			t.Fatalf("body inherited header timeout: %v", err)
		case <-time.After(2 * limit):
		}
		sendTCP(t, c, "b")
		if err := awaitError(t, finished); err != nil {
			t.Fatal(err)
		}
		expectTCP(t, r, 204, "")
	})
	for _, mode := range []string{"idle", "idle-inherit", "idle-disabled"} {
		t.Run(mode, func(t *testing.T) {
			options := DefaultHTTPOptions()
			options.IdleTimeout = limit
			if mode == "idle-inherit" {
				options.IdleTimeout = 0
				options.ReadTimeout = limit
			}
			if mode == "idle-disabled" {
				options.IdleTimeout = -1
				options.ReadTimeout = limit
			}
			p := startTCPWithOptions(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) }, options)
			c, r := p.dial(t)
			sendTCP(t, c, getTCP)
			expectTCP(t, r, 204, "")
			if mode == "idle-disabled" {
				c.SetReadDeadline(time.Now().Add(2 * limit))
				_, err := r.ReadByte()
				timeout(t, err)
				c.SetReadDeadline(time.Now().Add(3 * time.Second))
				sendTCP(t, c, getTCP)
				expectTCP(t, r, 204, "")
				return
			}
			c.SetReadDeadline(time.Now().Add(3 * time.Second))
			_, err := r.ReadByte()
			if !errors.Is(err, io.EOF) {
				t.Fatalf("idle connection stayed open: %v", err)
			}
		})
	}
	t.Run("header-size-not-body-size", func(t *testing.T) {
		options := DefaultHTTPOptions()
		options.MaxHeaderBytes = 128
		var hits atomic.Int32
		p := startTCPWithOptions(t, func(w http.ResponseWriter, r *http.Request) {
			hits.Add(1)
			_, err := io.Copy(io.Discard, r.Body)
			if err != nil {
				t.Error(err)
			}
			w.WriteHeader(204)
		}, options)
		c, r := p.dial(t)
		sendTCP(t, c, "GET / HTTP/1.1\r\nHost: local\r\nX-Large: "+strings.Repeat("a", 8192)+"\r\n\r\n")
		body := responseTCP(t, r, 431)
		io.Copy(io.Discard, body)
		body.Close()
		if hits.Load() != 0 {
			t.Fatal("oversized headers entered handler")
		}
		c, r = p.dial(t)
		sendTCP(t, c, "POST / HTTP/1.1\r\nHost: local\r\nContent-Length: 8192\r\n\r\n"+strings.Repeat("a", 8192))
		expectTCP(t, r, 204, "")
		if hits.Load() != 1 {
			t.Fatal("header limit affected body")
		}
	})
	t.Run("write-is-not-business-deadline", func(t *testing.T) {
		options := DefaultHTTPOptions()
		options.WriteTimeout = limit
		entered, release := make(chan struct{}), make(chan struct{})
		finish := sync.OnceFunc(func() { close(release) })
		defer finish()
		finished := make(chan error, 1)
		p := startTCPWithOptions(t, func(w http.ResponseWriter, r *http.Request) {
			close(entered)
			<-release
			if err := r.Context().Err(); err != nil {
				t.Error("write deadline canceled business", err)
			}
			_, err := io.WriteString(w, strings.Repeat("a", 64<<10))
			finished <- err
		}, options)
		c, r := p.dial(t)
		sendTCP(t, c, getTCP)
		parityAwait(t, entered)
		c.SetReadDeadline(time.Now().Add(2 * limit))
		_, err := r.ReadByte()
		timeout(t, err)
		finish()
		timeout(t, awaitError(t, finished))
	})
}
