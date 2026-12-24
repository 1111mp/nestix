package cli

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"github.com/1111mp/gin-app/internal/watcher"
)

const devGenerator = "GINAPP_DEV_GENERATOR"

// The generator owns the package graph. Return only the published overlay path
// to the supervisor and let the OS reclaim the heap before the final build.
func compile(ctx context.Context, version, file string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, exe, "generate")
	cmd.Env = append(os.Environ(), devGenerator+"="+version)
	cmd.Stderr = os.Stderr
	// EOF lets the worker cancel nested Go commands and clean its staging
	// directory on both Unix and Windows. Bound shutdown if it gets stuck.
	pipe, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	defer pipe.Close()
	cmd.Cancel = pipe.Close
	cmd.WaitDelay = 5 * time.Second
	overlay, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("generate: %w", err)
	}
	if !filepath.IsAbs(string(overlay)) {
		return fmt.Errorf("generate: missing or invalid overlay path")
	}
	return goCommand(ctx, "build", string(overlay), "-o", file, ".")
}

func generateForDev(version, expected string) error {
	if version != expected {
		return fmt.Errorf("generator version changed from %s to %s; restart dev", expected, version)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	go func() {
		var b [1]byte
		os.Stdin.Read(b[:])
		cancel()
	}()
	return withAssembly(ctx, version, func(_, overlay string) error {
		_, err := os.Stdout.WriteString(overlay)
		return err
	})
}

func dev(version string, poll bool, timeout time.Duration) error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := checkVersion(ctx, version); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "ginapp-dev-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	m := watcher.New(poll)
	defer m.Close()
	var live *child
	defer func() { live.stop() }()
	for n := 1; m.Next(ctx); n++ {
		file := filepath.Join(tmp, fmt.Sprintf("v%d", n))
		if runtime.GOOS == "windows" {
			file += ".exe"
		}
		log.Printf("dev: preparing v%d", n)
		done := make(chan error, 1)
		buildCtx, stopBuild := context.WithCancel(ctx)
		go func() { done <- compile(buildCtx, version, file) }()
		err, stale := m.Finish(ctx, stopBuild, done)
		stopBuild()
		if m.Err() != nil {
			break
		}
		if ctx.Err() != nil {
			return nil
		}
		if stale {
			os.Remove(file)
			log.Printf("dev: discarded v%d, source changed during build", n)
			continue
		}
		var next *child
		if err == nil {
			if live != nil {
				live.stop()
				os.Remove(live.file)
				live = nil
			}
			next, err = start(ctx, file, timeout)
			if err != nil {
				err = fmt.Errorf("start failed: %w", err)
			}
		}
		if ctx.Err() != nil {
			next.stop()
			return nil
		}
		if err != nil {
			os.Remove(file)
			if live != nil {
				select {
				case <-live.done:
					os.Remove(live.file)
					live = nil
				default:
				}
			}
			if live == nil {
				log.Printf("dev: v%d %v; not listening", n, err)
			} else {
				log.Printf("dev: v%d %v; still serving %s pid=%d", n, err, live.name(), live.cmd.Process.Pid)
			}
			continue
		}
		live = next
		log.Printf("dev: serving %s pid=%d addr=%s", live.name(), live.cmd.Process.Pid, live.addr)
	}
	if err := m.Err(); err != nil {
		return fmt.Errorf("dev: fsnotify: %w (use --watch=poll for explicit polling)", err)
	}
	return nil
}
