package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync/atomic"
	"time"

	"github.com/1111mp/nestix/internal/launch"
)

type child struct {
	file     string
	cmd      *exec.Cmd
	done     chan struct{}
	shutdown io.WriteCloser
	addr     string
	routes   map[string]string
	running  atomic.Bool
}

func (c *child) exited() bool {
	select {
	case <-c.done:
		return true
	default:
		return false
	}
}

func (c *child) stop() {
	if c == nil {
		return
	}
	c.running.Store(false)
	c.shutdown.Close()
	select {
	case <-c.done:
	case <-time.After(17 * time.Second):
		warn("Forcing application to stop.")
		c.cmd.Process.Kill()
		<-c.done
	}
}

func start(ctx context.Context, file string, timeout time.Duration) (*child, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	r, w, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	streaming := false
	defer func() {
		if !streaming {
			r.Close()
		}
	}()
	defer w.Close()
	cmd := exec.Command(file)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	fd, err := inheritStatus(cmd, w)
	if err != nil {
		return nil, err
	}
	cmd.Env = append(os.Environ(), launch.Marker+"=dev", fmt.Sprintf("%s=%d", launch.ReadyMarker, fd))
	// Set Gin's native mode before package initialization in this child only.
	if os.Getenv("GIN_MODE") == "" {
		cmd.Env = append(cmd.Env, "GIN_MODE=release")
	}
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
	go func() {
		err := cmd.Wait()
		close(c.done)
		if c.running.Load() {
			if err != nil {
				failure("Application exited: %v", err)
			} else {
				warn("Application exited.")
			}
		}
	}()
	wait, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var status launch.Status
	result := make(chan error, 1)
	decoder := json.NewDecoder(r)
	go func() { result <- decoder.Decode(&status) }()
	select {
	case err = <-result:
		if err == nil {
			err = wait.Err()
		}
		if err == nil && status.Error != "" {
			// Give Fx time to roll back earlier hooks after a bind failure.
			c.stop()
			return nil, errors.New(status.Error)
		}
		if err == nil && status.Addr == "" {
			err = errors.New("empty listener address")
		}
	case <-wait.Done():
		err = wait.Err()
	}
	if err != nil {
		shutdown.Close()
		cmd.Process.Kill()
		<-c.done
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, fmt.Errorf("listener startup timed out after %s", timeout)
		}
		if errors.Is(err, io.EOF) {
			if code := cmd.ProcessState.ExitCode(); code >= 0 {
				return nil, fmt.Errorf("Application exited before listening (code %d).", code)
			}
			return nil, fmt.Errorf("Application exited before listening (%v).", cmd.ProcessState)
		}
		return nil, err
	}
	c.addr = status.Addr
	c.routes = status.Routes
	c.running.Store(true)
	// Keep the same decoder: it may have buffered the first access record.
	streaming = true
	go func() {
		defer r.Close()
		for {
			var a launch.Access
			if err := decoder.Decode(&a); err != nil {
				return
			}
			logHTTP(a.Method, a.Pattern, a.Status, a.Elapsed)
		}
	}()
	return c, nil
}
