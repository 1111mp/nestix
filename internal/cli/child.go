package cli

import (
	"bufio"
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/1111mp/gin-app/internal/launch"
)

type child struct {
	file string
	cmd  *exec.Cmd
	done chan struct{}
	err  error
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

// Only the child that bound the listener can acknowledge startup. A TCP
// probe could mistake an unrelated process occupying the port for our app.
func start(ctx context.Context, file string) (*child, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	r, w, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	cmd := exec.Command(file)
	cmd.Env = append(os.Environ(), launch.ReadyMarker+"=1", launch.Marker+"=dev")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	cmd.ExtraFiles = []*os.File{w}
	err = cmd.Start()
	w.Close()
	if err != nil {
		return nil, err
	}
	c := &child{file: file, cmd: cmd, done: make(chan struct{})}
	go func() {
		c.err = cmd.Wait()
		close(c.done)
		if c.err != nil {
			log.Printf("dev: %s pid=%d exited: %v", c.name(), cmd.Process.Pid, c.err)
		}
	}()
	ready := make(chan string, 1)
	go func() {
		line, err := bufio.NewReader(r).ReadString('\n')
		if err == nil {
			ready <- strings.TrimSpace(line)
		}
	}()
	select {
	case addr := <-ready:
		log.Printf("dev: serving %s pid=%d addr=%s", c.name(), cmd.Process.Pid, addr)
		return c, nil
	case <-c.done:
		return nil, fmt.Errorf("exited before listening (%v)", c.err)
	case <-ctx.Done():
		c.stop()
		return nil, ctx.Err()
	case <-time.After(32 * time.Second):
		c.stop()
		return nil, fmt.Errorf("listener startup timed out")
	}
}
