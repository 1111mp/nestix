package main

import (
	"bytes"
	"context"
	"log"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/fsnotify/fsnotify"
)

func put(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func watchProject(t *testing.T) *monitor {
	t.Helper()
	t.Chdir(t.TempDir())
	put(t, "main.go", "initial")
	m := new(monitor)
	m.reset()
	t.Cleanup(m.close)
	if m.watcher == nil {
		t.Fatal("expected fsnotify")
	}
	return m
}

func change(t *testing.T, m *monitor, edit func()) {
	t.Helper()
	before := maps.Clone(m.files)
	edit()
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	if _, ok := new(runningApp).next(ctx, m, before, nil); !ok {
		t.Fatalf("change missed: %v", m.files)
	}
}

func TestWatchTree(t *testing.T) {
	m := watchProject(t)
	move := func(a, b string) {
		t.Helper()
		if err := os.Rename(a, b); err != nil {
			t.Fatal(err)
		}
	}
	change(t, m, func() { put(t, "a/b/file.go", "new") })
	change(t, m, func() { put(t, "a/b/file.go", "changed") })
	change(t, m, func() { move("a", ".outside") })
	if len(m.files) != 1 || len(m.dirs) != 1 {
		t.Fatal(m.files, m.dirs)
	}
	change(t, m, func() { move(".outside", "installed") })
	change(t, m, func() { put(t, "installed/b/file.go", "again") })
	change(t, m, func() { move("installed", "moved") })
	if _, ok := m.files["moved/b/file.go"]; !ok || len(m.files) != 2 || m.poll != nil {
		t.Fatal(m.files, m.dirs)
	}
}

func TestWatchRecovery(t *testing.T) {
	m := watchProject(t)
	var messages bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&messages)
	t.Cleanup(func() { log.SetOutput(prev) })
	old := m.watcher
	put(t, "missed.go", "missed")
	m.failure(fsnotify.ErrEventOverflow, true)
	if m.watcher == nil || m.watcher == old || len(m.files) != 2 || !strings.Contains(messages.String(), "rescanning") {
		t.Fatal(messages.String(), m.files)
	}
	change(t, m, func() { put(t, "missed.go", "changed") })
	// A closed backend deterministically rejects Add for the new subtree.
	m.watcher.Close()
	put(t, "new/dir.go", "new")
	m.dirty["new"] = true
	err := m.flush()
	if err == nil {
		t.Fatal("expected registration error")
	}
	m.fallback(err)
	if m.poll == nil || !strings.Contains(messages.String(), "watch new:") || !strings.Contains(messages.String(), "falling back to watch=poll (1s)") {
		t.Fatal(messages.String())
	}
	change(t, m, func() { put(t, "main.go", "after fallback") })
}

func TestWatchFilters(t *testing.T) {
	m := watchProject(t)
	for _, p := range []string{"vendor/a.go", "testdata/a.go", "_tmp/a.go", ".tmp/a.go", "abc/a_test.go", "abc/routes_gen.go", "abc/go.mod", "abc/notes.txt"} {
		put(t, p, "ignored")
	}
	put(t, "abc/file.s", "asm")
	put(t, "go.mod", "module")
	put(t, "go.sum", "hash")
	if err := m.scan(); err != nil || len(m.files) != 4 {
		t.Fatal(err, m.files)
	}
}

// A poll can land between adding the linker fixture and fixing the annotation.
func TestPollMultiFileSave(t *testing.T) {
	t.Chdir(t.TempDir())
	put(t, "handler.go", "@POTS")
	synctest.Test(t, func(t *testing.T) {
		var m monitor
		m.fallback(nil)
		defer m.close()
		before := m.files
		ready := make(chan struct{})
		go func() {
			new(runningApp).next(t.Context(), &m, before, nil)
			close(ready)
		}()
		synctest.Wait()
		put(t, "broken.s", "// empty")
		time.Sleep(time.Second)
		synctest.Wait()
		select {
		case <-ready:
			t.Fatal("poll started a build with only broken.s added and @POTS still present")
		default:
		}
		put(t, "broken.go", "func missing()")
		put(t, "handler.go", "@POST")
		select {
		case <-ready:
		case <-time.After(3 * debounce):
			t.Fatal("completed save was not picked up")
		}
		got := m.files
		m.rescan()
		if len(got) != 3 || !maps.Equal(got, m.files) {
			t.Fatal("incomplete revision", got)
		}
	})
}
