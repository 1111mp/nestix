//go:build !windows && !ginapp_relay

package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"github.com/1111mp/gin-app/internal/launch"
)

type child struct {
	file     string
	cmd      *exec.Cmd
	done     chan struct{}
	err      error
	addr     string
	listener *net.TCPListener
}

func (c *child) name() string { return filepath.Base(c.file) }

func (c *child) stop() {
	if c == nil {
		return
	}
	_ = c.cmd.Process.Signal(syscall.SIGTERM)
	select {
	case <-c.done:
	case <-time.After(17 * time.Second):
		log.Printf("dev: forcing %s to stop", c.name())
		_ = c.cmd.Process.Kill()
		<-c.done
	}
}

// Each generation owns a duplicate so an unexpected exit releases its
// reservation without closing a replacement's listener.
func reserve(ctx context.Context, addr string, live *child) (*net.TCPListener, error) {
	if live != nil && live.addr == addr {
		f, err := live.listener.File()
		if err == nil {
			defer f.Close()
			ln, err := net.FileListener(f)
			if err != nil {
				return nil, err
			}
			return ln.(*net.TCPListener), nil
		}
		if !errors.Is(err, net.ErrClosed) {
			return nil, err
		}
	}
	var cfg net.ListenConfig
	ln, err := cfg.Listen(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	return ln.(*net.TCPListener), nil
}

func (c *child) handoff(ctx context.Context, conn net.Conn, live *child) error {
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	if err := json.NewDecoder(io.LimitReader(conn, 4096)).Decode(&c.addr); err != nil {
		return err
	}
	ln, err := reserve(ctx, c.addr, live)
	if err != nil {
		return err
	}
	c.listener = ln
	f, err := ln.File()
	if err != nil {
		return err
	}
	defer f.Close()
	if err := launch.SendListener(conn, f); err != nil {
		return err
	}
	var ready [1]byte
	if _, err := io.ReadFull(conn, ready[:]); err != nil {
		return err
	}
	if ready[0] != 1 {
		return errors.New("invalid readiness message")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	_, err = conn.Write([]byte{1})
	return err
}

func start(ctx context.Context, file string, live *child, timeout time.Duration) (*child, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	conn, w, err := launch.DevSocket()
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	cmd := exec.Command(file)
	cmd.Env = append(os.Environ(), launch.ReadyMarker+"=socket", launch.Marker+"=dev")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	cmd.ExtraFiles = []*os.File{w}
	err = cmd.Start()
	w.Close()
	if err != nil {
		return nil, err
	}
	c := &child{file: file, cmd: cmd, done: make(chan struct{})}
	ready, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	go func() {
		c.err = cmd.Wait()
		close(c.done)
		conn.Close()
		if c.err != nil {
			log.Printf("dev: %s pid=%d exited: %v", c.name(), cmd.Process.Pid, c.err)
		}
	}()
	err = c.handoff(ready, conn, live)
	if err != nil {
		conn.Close()
		cause := ready.Err()
		if c.listener != nil {
			c.listener.Close()
		}
		c.stop()
		if cause == context.DeadlineExceeded {
			return nil, fmt.Errorf("listener startup timed out after %s", timeout)
		}
		if cause != nil {
			return nil, cause
		}
		if errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed) {
			return nil, fmt.Errorf("exited before listening (%v)", c.err)
		}
		return nil, err
	}
	go func() { <-c.done; c.listener.Close() }()
	return c, nil
}
