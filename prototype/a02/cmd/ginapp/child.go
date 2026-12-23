package main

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
)

type child struct {
	file string
	cmd  *exec.Cmd
	done chan error
}

func (c *child) name() string { return filepath.Base(c.file) }

func (c *child) stop() {
	if c == nil {
		return
	}
	_ = c.cmd.Process.Signal(syscall.SIGTERM)
	select {
	case <-c.done:
	case <-time.After(5 * time.Second):
		log.Printf("dev: forcing %s to stop", c.name())
		_ = c.cmd.Process.Kill()
		<-c.done
	}
}

// Only the child that bound the listener can acknowledge startup. A TCP
// probe could mistake an unrelated process occupying the port for our demo.
func start(ctx context.Context, file string) (*child, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	r, w, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	cmd := exec.Command(file, "-dev")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	cmd.ExtraFiles = []*os.File{w}
	err = cmd.Start()
	w.Close()
	if err != nil {
		return nil, err
	}
	c := &child{file, cmd, make(chan error, 1)}
	go func() { c.done <- cmd.Wait() }()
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
	case err := <-c.done:
		return nil, fmt.Errorf("exited before listening (%v)", err)
	case <-ctx.Done():
		c.stop()
		return nil, ctx.Err()
	case <-time.After(15 * time.Second):
		c.stop()
		return nil, fmt.Errorf("listener startup timed out")
	}
}
