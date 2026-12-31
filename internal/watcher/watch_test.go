package watcher

import (
	"bytes"
	"context"
	"errors"
	"log"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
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

func watchProject(t *testing.T) *Monitor {
	t.Helper()
	t.Chdir(t.TempDir())
	put(t, "main.go", "initial")
	m := New(false, t.Logf)
	t.Cleanup(m.Close)
	if m.watcher == nil {
		t.Fatal("expected fsnotify")
	}
	return m
}

func change(t *testing.T, m *Monitor, edit func()) {
	t.Helper()
	m.last = maps.Clone(m.files)
	edit()
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	if !m.Next(ctx) {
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
	if _, ok := m.files[filepath.FromSlash("moved/b/file.go")]; !ok || len(m.files) != 2 {
		t.Fatal(m.files, m.dirs)
	}
}

func TestWatchRecovery(t *testing.T) {
	m := watchProject(t)
	var messages bytes.Buffer
	m.warn = log.New(&messages, "", 0).Printf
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
	if !strings.Contains(err.Error(), "watch new:") {
		t.Fatal(err)
	}
}

func TestFatalWatchDuringBuild(t *testing.T) {
	m := watchProject(t)
	if !m.Next(t.Context()) {
		t.Fatal("missing initial build")
	}
	failures := make(chan error, 1)
	cause := errors.New("watch failed")
	failures <- cause
	m.failures = failures
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	done := make(chan error)
	go func() { <-ctx.Done(); done <- ctx.Err() }()
	if _, stale := m.Finish(ctx, cancel, done); !stale || !errors.Is(m.Err(), cause) || ctx.Err() != context.Canceled || m.Next(t.Context()) {
		t.Fatal(m.Err(), ctx.Err())
	}
}

func TestClosedEvents(t *testing.T) {
	m := watchProject(t)
	events := make(chan fsnotify.Event)
	close(events)
	m.events = events
	if m.Next(t.Context()) || m.Err() == nil {
		t.Fatal(m.Err())
	}
}

func TestWatchFilters(t *testing.T) {
	m := watchProject(t)
	for _, p := range []string{"vendor/a.go", "testdata/a.go", "_tmp/a.go", ".tmp/a.go", "abc/a_test.go", "abc/go.mod", "abc/notes.txt"} {
		put(t, p, "ignored")
	}
	put(t, "abc/file.s", "asm")
	put(t, "nestix.yaml", "pin")
	put(t, "abc/routes_gen.go", "source")
	put(t, "go.mod", "module")
	put(t, "go.sum", "hash")
	if err := m.scan(); err != nil || len(m.files) != 6 {
		t.Fatal(err, m.files)
	}
}

func TestAtomicMultiFileSave(t *testing.T) {
	m := watchProject(t)
	change(t, m, func() {
		put(t, "broken.s", "asm")
		put(t, ".tmp", "replacement")
		if err := os.Rename(".tmp", "main.go"); err != nil {
			t.Fatal(err)
		}
	})
	got := m.files
	if err := m.scan(); err != nil || len(got) != 2 || !maps.Equal(got, m.files) {
		t.Fatal(err, got)
	}
}

func TestDiscardChangedBuild(t *testing.T) {
	m := watchProject(t)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	if !m.Next(ctx) {
		t.Fatal("missing initial build")
	}
	put(t, "main.go", "b")
	// Queue an edit before handoff regardless of OS delivery latency.
	events := make(chan fsnotify.Event, 1)
	events <- fsnotify.Event{Name: "main.go", Op: fsnotify.Write}
	m.events = events
	done := make(chan error, 1)
	done <- nil
	if err, stale := m.Finish(ctx, cancel, done); err != nil || !stale {
		t.Fatal(err, stale)
	}
	if !m.Next(ctx) || !maps.Equal(m.last, m.files) {
		t.Fatal("missing replacement build")
	}
	cancel()
	done <- context.Canceled
	if err, stale := m.Finish(ctx, cancel, done); err != context.Canceled || !stale || len(done) != 0 {
		t.Fatal("did not join canceled build", err, stale)
	}
}

func TestReplaceTreeAndIgnoreOutput(t *testing.T) {
	m := watchProject(t)
	change(t, m, func() { put(t, "internal/users/controller.go", "first") })
	put(t, ".next/users/controller.go", "first")
	ctx, cancel := context.WithTimeout(t.Context(), 600*time.Millisecond)
	defer cancel()
	m.last = maps.Clone(m.files)
	if err := os.Rename("internal", ".old"); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(".next", "internal"); err != nil {
		t.Fatal(err)
	}
	put(t, ".nestix/generated/assembly.go", "generated")
	if m.Next(ctx) {
		t.Fatal("identical replacement or generated file triggered a rebuild")
	}
	change(t, m, func() { put(t, "internal/users/controller.go", "changed") })
}

func TestExplicitPoll(t *testing.T) {
	t.Chdir(t.TempDir())
	put(t, "main.go", "a")
	m := New(true, t.Logf)
	defer m.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	if m.watcher != nil || m.poll == nil || !m.Next(ctx) {
		t.Fatal("expected explicit polling")
	}
	put(t, "main.go", "b")
	done := make(chan error, 1)
	done <- nil
	if err, stale := m.Finish(ctx, cancel, done); err != nil || !stale || !m.Next(ctx) {
		t.Fatal("missed edit during build", err)
	}
	change(t, m, func() { put(t, "internal/users/controller.go", "new") })
}

func TestOnlyEdits(t *testing.T) {
	a, b := capture("a.go", []byte("a")), capture("a.go", []byte("b"))
	accept := func(path, before, after string) bool { return path == "a.go" && before == "a" && after == "b" }
	m := Monitor{last: sources{"a.go": b, "c.go": a}}
	if m.OnlyEdits(accept) {
		t.Fatal("initial revision")
	}
	m.previous = sources{"a.go": a, "c.go": a}
	if !m.OnlyEdits(accept) {
		t.Fatal("in-place edit")
	}
	for _, bad := range []sources{
		{"a.go": a, "c.go": a},
		{"a.go": b},
		{"a.go": b, "d.go": a},
		{"a.go": b, "c.go": b},
		{"a.go": b, "c.go": a, "x.go": b},
		{"a.go": capture("a.go", make([]byte, 256<<10+1)), "c.go": a},
	} {
		m.last = bad
		if m.OnlyEdits(accept) {
			t.Fatal("accepted uncertain snapshot")
		}
	}
}

func TestMovePreexistingTree(t *testing.T) {
	t.Chdir(t.TempDir())
	put(t, "pkg/deep/用户/controller.go", "before")
	m := New(false, t.Logf)
	t.Cleanup(m.Close)
	if !m.Next(t.Context()) || m.watcher == nil || m.poll != nil {
		t.Fatalf("native watch failed: %v", m.Err())
	}
	change(t, m, func() {
		if err := os.Rename("pkg", ".archive"); err != nil {
			t.Fatal(err)
		}
	})
	if len(m.files) != 0 || len(m.dirs) != 1 {
		t.Fatal(m.files, m.dirs)
	}
	// A recursive backend can still see activity below excluded directories.
	// Neither those writes nor a new directory inside them may enter the index.
	for _, name := range []string{".archive/deep/用户/controller.go", ".nestix/new", "vendor/lib/file.go"} {
		if m.mark(fsnotify.Event{Name: filepath.FromSlash(name), Op: fsnotify.Create}) {
			t.Fatalf("accepted ignored path %q", name)
		}
	}
	change(t, m, func() {
		put(t, ".archive/deep/用户/controller.go", "ignored")
		put(t, "pkg/deep/用户/controller.go", "replacement")
	})
	change(t, m, func() { put(t, "pkg/deep/用户/controller.go", "updated") })
	path := filepath.FromSlash("pkg/deep/用户/controller.go")
	if len(m.files) != 1 || m.files[path].text != "updated" {
		t.Fatal(m.files)
	}
}

func TestCloseReleasesWatch(t *testing.T) {
	m := watchProject(t)
	m.Close()
	timeout := time.After(3 * time.Second)
	for events, failures := m.events, m.failures; events != nil || failures != nil; {
		select {
		case _, open := <-events:
			if !open {
				events = nil
			}
		case _, open := <-failures:
			if !open {
				failures = nil
			}
		case <-timeout:
			t.Fatal("watch channels still open after Close")
		}
	}
}
