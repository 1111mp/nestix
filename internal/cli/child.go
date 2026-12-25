package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/1111mp/gin-app/internal/launch"
)

type child struct {
	file     string
	cmd      *exec.Cmd
	done     chan struct{}
	shutdown io.WriteCloser
	addr     string
}

func (c *child) name() string { return filepath.Base(c.file) }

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
	c.shutdown.Close()
	select {
	case <-c.done:
	case <-time.After(17 * time.Second):
		log.Printf("dev: forcing %s to stop", c.name())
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
	go func() {
		err := cmd.Wait()
		close(c.done)
		if err != nil {
			log.Printf("dev: %s pid=%d exited: %v", c.name(), cmd.Process.Pid, err)
		}
	}()
	wait, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var status launch.Status
	result := make(chan error, 1)
	go func() { result <- json.NewDecoder(io.LimitReader(r, 4096)).Decode(&status) }()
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
			return nil, fmt.Errorf("exited before listening (%v)", cmd.ProcessState)
		}
		return nil, err
	}
	c.addr = status.Addr
	return c, nil
}
