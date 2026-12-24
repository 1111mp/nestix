package cli

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/1111mp/gin-app/internal/compiler"
	"github.com/1111mp/gin-app/internal/watcher"
)

func compile(ctx context.Context, version, file string) error {
	if err := checkVersion(ctx, version); err != nil {
		return err
	}
	overlay, err := compiler.GenerateContext(ctx, ".")
	if err != nil {
		return fmt.Errorf("generate: %w", err)
	}
	return goCommand(ctx, "build", overlay, "-o", file, ".")
}

func dev(version string, poll bool) error {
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
		log.Printf("dev: preparing v%d", n)
		done := make(chan error, 1)
		go func() { done <- compile(ctx, version, file) }()
		err, stale := m.Finish(ctx, done)
		if ctx.Err() != nil {
			return nil
		}
		if stale {
			os.Remove(file)
			log.Printf("dev: discarded v%d, source changed during build", n)
			continue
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
		// Release the old port only after the replacement has linked successfully.
		if live != nil {
			live.stop()
			os.Remove(live.file)
		}
		live, err = start(ctx, file)
		if err != nil {
			os.Remove(file)
			if ctx.Err() != nil {
				return nil
			}
			log.Printf("dev: v%d start failed: %v; not listening", n, err)
		}
	}
	return nil
}
