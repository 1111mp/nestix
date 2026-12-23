package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/1111mp/gin-app/prototype/a02/generate"
)

// Hash content, not timestamps. Atomic editor renames and identical rewrites
// have the same semantics as direct writes. Never feed generated tables back in.
func snapshot() (string, error) {
	h := sha256.New()
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if path != "." && (strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") || name == "vendor" || name == "testdata") {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() || !d.Type().IsRegular() || name == "routes_gen.go" || strings.HasSuffix(name, "_test.go") {
			return nil
		}
		if path != "go.mod" && path != "go.sum" && !strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, ".s") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		fmt.Fprintf(h, "%q:%x\n", path, sha256.Sum256(data))
		return nil
	})
	return string(h.Sum(nil)), err
}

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

func dev(ctx context.Context) error {
	tmp, err := os.MkdirTemp("", "ginapp-dev-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	var live *child
	defer func() { live.stop() }()
	var seen, attempted string
	var version int
	var scanError string
	log.Print("dev: watching for changes")
	for {
		var exit <-chan error
		if live != nil {
			exit = live.done
		}
		select {
		case <-ctx.Done():
			return nil
		case err := <-exit:
			log.Printf("dev: %s exited (%v), not listening", live.name(), err)
			os.Remove(live.file)
			live = nil
			continue
		case <-tick.C:
		}
		current, err := snapshot()
		if err != nil {
			if err.Error() != scanError {
				log.Printf("dev: scan: %v", err)
				scanError = err.Error()
			}
			continue
		}
		scanError = ""
		// Require two matching samples and serialize generation, build and handoff.
		if current != seen {
			seen = current
			continue
		}
		if current == attempted {
			continue
		}
		attempted = current
		version++
		file := filepath.Join(tmp, fmt.Sprintf("v%d", version))
		log.Printf("dev: preparing v%d", version)
		err = compile(ctx, file)
		if ctx.Err() != nil {
			return nil
		}
		latest, scanErr := snapshot()
		if scanErr != nil || latest != current {
			log.Printf("dev: discarded v%d, source changed or unreadable", version)
			os.Remove(file)
			seen, attempted = "", ""
			continue
		}
		if err != nil {
			os.Remove(file)
			if live == nil {
				log.Printf("dev: v%d %v; not listening", version, err)
			} else {
				log.Printf("dev: v%d %v; still serving %s pid=%d", version, err, live.name(), live.cmd.Process.Pid)
			}
			continue
		}
		previous := live
		previous.stop()
		live, err = start(ctx, file)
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
			live, err = start(ctx, previous.file)
			if err != nil {
				log.Printf("dev: rollback failed: %v", err)
				os.Remove(previous.file)
			}
		}
		if live == nil {
			log.Print("dev: not listening")
		}
	}
}
