//go:build windows || ginapp_relay

package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/1111mp/gin-app/internal/launch"
)

type child struct {
	file     string
	cmd      *exec.Cmd
	done     chan struct{}
	shutdown io.WriteCloser
	listener *relay
	backend  string
}

func (c *child) name() string { return filepath.Base(c.file) }

func (c *child) stop() {
	if c == nil {
		return
	}
	c.shutdown.Close()
	select {
	case <-c.done:
	case <-time.After(17 * time.Second):
		log.Printf("dev: forcing %s to stop", c.name())
		c.cmd.Process.Kill()
		<-c.done
	}
}

// Keep the public listener across generations. An exiting child can retire
// only its own listener, never a successor that has already taken ownership.
type relay struct {
	net.Listener
	addr    string
	mu      sync.Mutex
	current *child
}

func (r *relay) retire(c *child) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.current == c {
		r.current = nil
		r.Close()
	}
}

func (c *child) publish(ctx context.Context, live *child, ready launch.RelayReady) error {
	if ready.Port < 1 || ready.Port > 65535 {
		return errors.New("invalid dev backend port")
	}
	c.backend = net.JoinHostPort("127.0.0.1", strconv.Itoa(ready.Port))
	if live != nil && live.listener.addr == ready.Addr {
		r := live.listener
		r.mu.Lock()
		if r.current == live {
			r.current = c
			c.listener = r
			r.mu.Unlock()
			return nil
		}
		r.mu.Unlock()
	}
	var cfg net.ListenConfig
	ln, err := cfg.Listen(ctx, "tcp", ready.Addr)
	if err != nil {
		return err
	}
	r := &relay{Listener: ln, addr: ready.Addr, current: c}
	c.listener = r
	// Route each request independently, even on a persistent client connection.
	// Never use HTTP_PROXY or pool connections to recycled loopback ports.
	proxy := &httputil.ReverseProxy{
		Transport: &http.Transport{DisableKeepAlives: true},
		Rewrite: func(p *httputil.ProxyRequest) {
			r.mu.Lock()
			target := r.current
			r.mu.Unlock()
			p.Out.URL.Scheme = "http"
			p.Out.URL.Host = ""
			if target != nil {
				p.Out.URL.Host = target.backend
			}
			p.Out.Host = p.In.Host
			p.SetXForwarded()
		},
	}
	srv := &http.Server{Handler: proxy, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 30 * time.Second}
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, net.ErrClosed) {
			log.Printf("dev: relay: %v", err)
		}
		srv.Shutdown(context.Background())
	}()
	return nil
}

func start(ctx context.Context, file string, live *child, timeout time.Duration) (*child, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	r, w, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	defer w.Close()
	cmd := exec.Command(file)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	fd, err := inheritStatus(cmd, w)
	if err != nil {
		return nil, err
	}
	cmd.Env = append(os.Environ(), launch.Marker+"=dev", fmt.Sprintf("%s=%d", launch.ReadyMarker, fd))
	shutdown, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		shutdown.Close()
		return nil, err
	}
	w.Close()
	c := &child{file: file, cmd: cmd, done: make(chan struct{}), shutdown: shutdown}
	wait, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var ready launch.RelayReady
	result := make(chan error, 1)
	go func() { result <- json.NewDecoder(io.LimitReader(r, 4096)).Decode(&ready) }()
	select {
	case err = <-result:
		if err == nil {
			err = wait.Err()
		}
		if err == nil {
			err = c.publish(wait, live, ready)
		}
	case <-wait.Done():
		err = wait.Err()
	}
	if err != nil {
		shutdown.Close()
		cmd.Process.Kill()
		cmd.Wait()
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, fmt.Errorf("listener startup timed out after %s", timeout)
		}
		if errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("exited before listening (%v)", cmd.ProcessState)
		}
		return nil, err
	}
	go func() {
		err := cmd.Wait()
		c.listener.retire(c)
		close(c.done)
		if err != nil {
			log.Printf("dev: %s pid=%d exited: %v", c.name(), cmd.Process.Pid, err)
		}
	}()
	return c, nil
}
