package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/1111mp/gin-app/prototype/a02/generate"
)

func compile(ctx context.Context, file string) error {
	if err := generate.RunContext(ctx, ".", false); err != nil {
		return fmt.Errorf("generate: %w", err)
	}
	cmd := exec.CommandContext(ctx, "go", "build", "-mod=readonly", "-o", file, "./cmd/demo")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("build: %w", err)
	}
	return nil
}

func dev(ctx context.Context, poll bool) error {
	tmp, err := os.MkdirTemp("", "ginapp-dev-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	var m monitor
	if poll {
		m.fallback(nil)
	} else {
		m.reset()
	}
	defer m.close()
	if m.files == nil {
		log.Print("dev: not listening")
	}
	var app runningApp
	defer func() { app.live.stop() }()
	var attempted sources
	for version := 1; ; version++ {
		if _, ok := app.next(ctx, &m, attempted, nil); !ok {
			return nil
		}
		attempted = maps.Clone(m.files)
		file := filepath.Join(tmp, fmt.Sprintf("v%d", version))
		log.Printf("dev: preparing v%d", version)
		done := make(chan error, 1)
		go func() { done <- compile(ctx, file); close(done) }()
		err, ok := app.next(ctx, &m, attempted, done)
		if !ok {
			<-done
			return nil
		}
		if app.stale {
			log.Printf("dev: discarded v%d, source changed or unreadable", version)
			os.Remove(file)
			attempted = nil
			continue
		}
		if err != nil {
			os.Remove(file)
			if app.live == nil {
				log.Printf("dev: v%d %v; not listening", version, err)
			} else {
				log.Printf("dev: v%d %v; still serving %s pid=%d", version, err, app.live.name(), app.live.cmd.Process.Pid)
			}
			continue
		}
		previous := app.live
		previous.stop()
		app.live, err = start(ctx, file)
		if err == nil {
			if previous != nil {
				os.Remove(previous.file)
			}
			continue
		}
		os.Remove(file)
		if ctx.Err() != nil {
			return nil
		}
		log.Printf("dev: v%d start failed: %v", version, err)
		if previous != nil {
			log.Printf("dev: restarting %s", previous.name())
			app.live, err = start(ctx, previous.file)
			if err != nil {
				log.Printf("dev: rollback failed: %v", err)
				os.Remove(previous.file)
			}
		}
		if app.live == nil {
			log.Print("dev: not listening")
		}
	}
}

type runningApp struct {
	live  *child
	stale bool
}

// Wait for a distinct revision, or for the compiler and any pending edits.
// Continue draining notifications while building. Only this loop owns the index.
func (a *runningApp) next(ctx context.Context, m *monitor, last sources, done <-chan error) (error, bool) {
	var exit <-chan error
	if a.live != nil {
		exit = a.live.done
	}
	var buildErr error
	building := done != nil
	a.stale = false
	var timer *time.Timer
	var quiet <-chan time.Time
	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()
	for ctx.Err() == nil {
		changed := !maps.Equal(last, m.files)
		// Once a different revision was observed, changing back cannot prove
		// which revision the compiler read.
		if building && changed {
			a.stale = true
		}
		ready := done == nil && quiet == nil && m.files != nil && (building || changed)
		// Give queued events priority over handoff, even when the compiler and
		// watcher became ready together.
		if ready {
			select {
			case e, ok := <-m.events:
				if !ok {
					m.fallback(errors.New("event stream closed"))
					continue
				}
				if !m.mark(e) {
					continue
				}
			case err, ok := <-m.failures:
				m.failure(err, ok)
				continue
			default:
				return buildErr, true
			}
		} else {
			select {
			case <-ctx.Done():
				return nil, false
			case err := <-exit:
				log.Printf("dev: %s exited (%v), not listening", a.live.name(), err)
				os.Remove(a.live.file)
				a.live = nil
				exit = nil
				continue
			case err := <-done:
				buildErr, done = err, nil
				if m.poll != nil {
					m.rescan()
				}
				continue
			case <-m.ticks:
				m.rescan()
				// A poll may split a multi-file save. Confirm a stable
				// snapshot before assigning a version. During compilation
				// any observed change must still invalidate the build.
				if building || m.files == nil || maps.Equal(last, m.files) {
					continue
				}
			case <-quiet:
				quiet = nil
				if m.poll != nil {
					previous := m.files
					m.rescan()
					if m.files == nil || maps.Equal(previous, m.files) || maps.Equal(last, m.files) {
						continue
					}
					break // Still changing, restart the debounce timer.
				}
				if err := m.flush(); err != nil {
					m.fallback(err)
				}
				continue
			case err, ok := <-m.failures:
				m.failure(err, ok)
				quiet = nil
				continue
			case e, ok := <-m.events:
				if !ok {
					m.fallback(errors.New("event stream closed"))
					quiet = nil
					continue
				}
				if !m.mark(e) {
					continue
				}
			}
		}
		if timer == nil {
			timer = time.NewTimer(debounce)
		} else {
			timer.Reset(debounce)
		}
		quiet = timer.C
	}
	return nil, false
}
