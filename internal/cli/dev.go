package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/1111mp/gin-app/internal/compiler"
	"github.com/1111mp/gin-app/internal/watcher"
)

const (
	devGenerator = "GINAPP_DEV_GENERATOR"
	devDigest    = "GINAPP_DEV_DIGEST"
	devOutput    = "GINAPP_DEV_OUTPUT"
)

// Keep the package graph in a short-lived worker. Its validation build
// produces the exact executable used by the supervisor.
func compile(ctx context.Context, version, file string, key *string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, exe, "generate")
	cmd.Env = append(os.Environ(), devGenerator+"="+version, devOutput+"="+file, devDigest+"="+*key)
	var result strings.Builder
	cmd.Stdout = &result
	*key = ""
	var diagnostics strings.Builder
	cmd.Stderr = &diagnostics
	// EOF lets the worker cancel nested Go commands and clean its staging
	// directory on both Unix and Windows. Bound shutdown if it gets stuck.
	pipe, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	defer pipe.Close()
	cmd.Cancel = pipe.Close
	cmd.WaitDelay = 5 * time.Second
	if err := cmd.Run(); err != nil {
		if detail := strings.TrimSpace(diagnostics.String()); detail != "" {
			return errors.New(strings.TrimPrefix(detail, "ginapp: "))
		}
		return fmt.Errorf("generate: %w", err)
	}
	// The worker also emits non-fatal source diagnostics on successful builds.
	if diagnostics.Len() != 0 {
		fmt.Fprint(os.Stderr, diagnostics.String())
	} else {
		// Never reuse a revision with warnings. Their positions may move.
		*key = result.String()
	}
	if info, err := os.Lstat(file); err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("generate: missing or invalid dev executable")
	}
	return nil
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
	if err := checkVersion(ctx, version); err != nil {
		return err
	}
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	key, err := compiler.BuildRevision(ctx, dir, os.Getenv(devOutput), os.Getenv(devDigest))
	if err == nil {
		fmt.Print(key)
	}
	return err
}

func dev(version string, poll bool, timeout time.Duration) error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := checkVersion(ctx, version); err != nil {
		return err
	}
	base, err := filepath.Abs(os.TempDir())
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(base, "ginapp-dev-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	mode := "fsnotify"
	if poll {
		mode = "poll"
	}
	m := watcher.New(poll, warn)
	defer m.Close()
	var key string
	var live *child
	var recovering bool
	defer func() { live.stop() }()
	for n := 1; m.Next(ctx); n++ {
		file := filepath.Join(tmp, fmt.Sprintf("v%d", n))
		if runtime.GOOS == "windows" {
			file += ".exe"
		}
		if n == 1 {
			info("Starting compilation in watch mode (%s)...", mode)
		} else {
			info("File change detected. Recompiling...")
		}
		if key != "" && !m.OnlyEdits(compiler.BusinessEdit) {
			key = ""
		}
		done := make(chan error, 1)
		buildCtx, stopBuild := context.WithCancel(ctx)
		go func() { done <- compile(buildCtx, version, file, &key) }()
		err, stale := m.Finish(ctx, stopBuild, done)
		stopBuild()
		if m.Err() != nil {
			break
		}
		if ctx.Err() != nil {
			return nil
		}
		if stale {
			key = ""
			os.Remove(file)
			warn("Source changed during compilation. Discarding result.")
			continue
		}
		var next *child
		stage := "Compilation"
		if err == nil {
			success("Compilation successful.")
			stage = "Application startup"
			if live != nil {
				live.stop()
				os.Remove(live.file)
				live = nil
			}
			next, err = start(ctx, file, timeout)
			if err == nil && next.exited() {
				next.stop()
				err = fmt.Errorf("process exited during startup")
			}
		}
		if ctx.Err() != nil {
			next.stop()
			return nil
		}
		if err != nil {
			os.Remove(file)
			key = ""
			recovering = true
			if live != nil && live.exited() {
				live.stop()
				os.Remove(live.file)
				live = nil
			}
			fmt.Fprintln(os.Stderr, err)
			failure("%s failed.", stage)
			if live == nil {
				warn("Application is not listening.")
			} else {
				warn("Previous application is still running.")
			}
			info("Watching for file changes.")
			continue
		}
		live = next
		if recovering {
			success("Application recovered at http://%s", live.addr)
			recovering = false
		} else {
			success("Application running at http://%s", live.addr)
		}
	}
	if err := m.Err(); err != nil {
		return fmt.Errorf("dev: fsnotify: %w (use --watch=poll for explicit polling)", err)
	}
	return nil
}
