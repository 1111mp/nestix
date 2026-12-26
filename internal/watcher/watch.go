// Package watcher tracks consumer source revisions for nestix dev.
package watcher

import (
	"context"
	"crypto/sha256"

	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fsnotify/fsnotify"
)

const debounce = 150 * time.Millisecond

// Immutable contents let the supervisor parse only changed files. Cloning
// a revision shares unchanged strings, including during a build.
type snapshot struct {
	digest [sha256.Size]byte
	text   string
}
type sources map[string]snapshot

func capture(path string, data []byte) snapshot {
	s := snapshot{digest: sha256.Sum256(data)}
	// Avoid retaining large generated sources or non-Go inputs.
	if strings.HasSuffix(path, ".go") && len(data) <= 256<<10 {
		s.text = string(data)
	}
	return s
}

func ignored(name string) bool {
	return name != "." && (strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") || name == "vendor" || name == "testdata")
}

func source(path string) bool {
	name := filepath.Base(path)
	return path == "nestix.yaml" || path == "go.mod" || path == "go.sum" || strings.HasSuffix(name, ".s") ||
		strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go")
}

// Only the dev loop owns the index and watcher, including during compilation.
type Monitor struct {
	warn      func(string, ...any)
	last      sources
	previous  sources
	invalid   bool
	watcher   *nativeWatcher
	events    <-chan fsnotify.Event
	failures  <-chan error
	dirs      map[string]bool
	files     sources
	dirty     map[string]bool
	err       error
	poll      *time.Ticker
	ticks     <-chan time.Time
	scanError string
}

func (m *Monitor) Close() {
	if m.watcher != nil {
		m.watcher.Close()
	}
	if m.poll != nil {
		m.poll.Stop()
	}
}

func (m *Monitor) reset() {
	m.Close()
	*m = Monitor{warn: m.warn, last: m.last, invalid: true, dirs: make(map[string]bool), dirty: make(map[string]bool)}
	w, err := newNativeWatcher()
	if err != nil {
		m.err = err
		return
	}
	m.watcher, m.events, m.failures = w, w.Events, w.Errors
	if err = m.scan(); err != nil {
		m.err = err
		return
	}
}

func (m *Monitor) failure(err error, ok bool) {
	if !ok {
		err = errors.New("error stream closed")
	}
	if errors.Is(err, fsnotify.ErrEventOverflow) {
		m.warn("Rebuilding watches and rescanning: %v", err)
		m.reset()
	} else {
		m.err = err
	}
}

func (m *Monitor) rescan() {
	if err := m.scan(); err != nil {
		m.files = nil
		m.invalid = true
		if err.Error() != m.scanError {
			m.warn("Scan failed: %v", err)
			m.scanError = err.Error()
		}
	} else {
		m.scanError = ""
	}
}

func (m *Monitor) scan() error {
	files := make(sources)
	if err := m.walk(".", files); err != nil {
		return err
	}
	m.files = files
	return nil
}

func (m *Monitor) walk(root string, files sources) error {
	return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if ignored(d.Name()) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			// Install before WalkDir lists children so writes during traversal are queued.
			if m.watcher != nil && !m.dirs[path] {
				if err := m.watcher.Add(path); err != nil {
					return fmt.Errorf("watch %s: %w", path, err)
				}
				m.dirs[path] = true
			}
			return nil
		}
		if !d.Type().IsRegular() || !source(path) {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		files[path] = capture(path, data)
		return nil
	})
}

func (m *Monitor) mark(e fsnotify.Event) bool {
	path := filepath.Clean(e.Name)
	if !filepath.IsLocal(path) || ignored(filepath.Base(path)) {
		return false
	}
	// Recursive notifications also include ignored trees and descendants of
	// newly created directories. The parent Create will scan the latter.
	if !m.dirs[filepath.Dir(path)] {
		return false
	}
	// A created path can be a populated directory without a source suffix.
	if !source(path) && !m.dirs[path] {
		if !e.Has(fsnotify.Create) {
			return false
		}
		info, err := os.Lstat(path)
		if (err == nil && !info.IsDir()) || errors.Is(err, fs.ErrNotExist) {
			return false
		}
	}
	m.dirty[path] = true
	return true
}

// Reconcile final paths, not individual rename/write operations. A replacement
// directory at the same name must acquire fresh watches for its new inodes.
func (m *Monitor) flush() error {
	for path := range m.dirty {
		// Reconcile a dirty tree once, even when the backend also reported
		// descendant events. Never follow a replaced ancestor into a symlink.
		if m.hasDirtyParent(path) {
			continue
		}
		if m.dirs[path] {
			prefix := path + string(filepath.Separator)
			for dir := range m.dirs {
				if dir == path || strings.HasPrefix(dir, prefix) {
					if err := m.watcher.Remove(dir); err != nil && !errors.Is(err, fsnotify.ErrNonExistentWatch) {
						return fmt.Errorf("unwatch %s: %w", dir, err)
					}
					delete(m.dirs, dir)
				}
			}
			for file := range m.files {
				if strings.HasPrefix(file, prefix) {
					delete(m.files, file)
				}
			}
		}
		delete(m.files, path)
		if _, err := os.Lstat(path); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err := m.walk(path, m.files); err != nil {
			return err
		}
	}
	clear(m.dirty)
	return nil
}

func (m *Monitor) hasDirtyParent(path string) bool {
	for dir := filepath.Dir(path); dir != "."; dir = filepath.Dir(dir) {
		if m.dirty[dir] {
			return true
		}
	}
	return false
}

// New starts monitoring the current directory. Call Close after the last build.
func New(poll bool, warn func(string, ...any)) *Monitor {
	m := &Monitor{warn: warn}
	if poll {
		m.poll = time.NewTicker(time.Second)
		m.ticks = m.poll.C
		m.rescan()
	} else {
		m.reset()
	}
	return m
}

// Err reports the terminal watch error, if any, after Next or Finish.
func (m *Monitor) Err() error { return m.err }

// Next waits for an initial or changed snapshot.
func (m *Monitor) Next(ctx context.Context) bool {
	if _, stale := m.next(ctx, m.last, nil, nil); stale {
		return false
	}
	m.previous, m.last = m.last, maps.Clone(m.files)
	if m.invalid {
		m.previous = nil
		m.invalid = false
	}
	return true
}

// OnlyEdits accepts a nonempty set of in-place edits between consecutive
// snapshots. Initial builds, resets, stale builds and tree changes fail closed.
func (m *Monitor) OnlyEdits(accept func(path, before, after string) bool) bool {
	if m.previous == nil || len(m.previous) != len(m.last) {
		return false
	}
	changed := false
	for path, after := range m.last {
		before, ok := m.previous[path]
		if !ok {
			return false
		}
		if before != after {
			if before.text == "" || after.text == "" || !accept(path, before.text, after.text) {
				return false
			}
			changed = true
		}
	}
	return changed
}

// Finish drains events until the build completes. A stale result must never run.
// Cancel and join the build on watch failure or shutdown so its temporary files can be removed.
func (m *Monitor) Finish(ctx context.Context, cancel context.CancelFunc, done <-chan error) (error, bool) {
	err, stale := m.next(ctx, m.last, cancel, done)
	if stale {
		m.last = nil
	}
	return err, stale
}

// Wait for a distinct revision, or for the compiler and any pending edits.
// Continue draining notifications while building. Only this loop owns the index.
func (m *Monitor) next(ctx context.Context, last sources, cancel context.CancelFunc, done <-chan error) (buildErr error, stale bool) {
	building := done != nil

	var timer *time.Timer
	var quiet <-chan time.Time
	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()
	for ctx.Err() == nil && m.err == nil {
		changed := !maps.Equal(last, m.files)
		// Once a different revision was observed, changing back cannot prove
		// which revision the compiler read.
		if building && changed {
			stale = true
		}
		ready := done == nil && quiet == nil && m.files != nil && (building || changed)
		// Give queued events priority over handoff, even when the compiler and
		// watcher became ready together.
		if ready {
			select {
			case e, ok := <-m.events:
				if !ok {
					m.err = errors.New("event stream closed")
					continue
				}
				if !m.mark(e) {
					continue
				}
			case err, ok := <-m.failures:
				m.failure(err, ok)
				continue
			default:
				return buildErr, stale
			}
		} else {
			select {
			case <-ctx.Done():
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
					m.err = err
				}
				continue
			case err, ok := <-m.failures:
				m.failure(err, ok)
				quiet = nil
				continue
			case e, ok := <-m.events:
				if !ok {
					m.err = errors.New("event stream closed")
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
	if done != nil {
		cancel()
		<-done
	}
	return ctx.Err(), true
}
