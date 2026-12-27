package compiler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	modulePrefix = ".nestix/modules/m"
	generated    = ".nestix/generated/"
	singleFile   = generated + "assembly.go"
	blobPrefix   = generated + "node-"
)

type manifest struct{ Replace map[string]string }

func (m manifest) bytes() []byte {
	b, _ := json.Marshal(m)
	return b
}

var (
	leafPath = regexp.MustCompile(`^\.nestix/modules/m[0-9a-f]{24}/assembly\.go$`)
	blobName = regexp.MustCompile(`^node-[0-9a-f]{64}\.go$`)
)

func parseManifest(data []byte) (manifest, bool) {
	var m manifest
	if json.Unmarshal(data, &m) != nil || m.Replace[virtual] == "" || !bytes.Equal(m.bytes(), data) {
		return manifest{}, false
	}
	if bytes.Equal(data, overlay(singleFile)) {
		return m, true
	}
	for path, file := range m.Replace {
		if (path != virtual && !leafPath.MatchString(path)) || !strings.HasPrefix(file, generated) || !blobName.MatchString(strings.TrimPrefix(file, generated)) {
			return manifest{}, false
		}
	}
	return m, true
}

func (a assembly) key(modular bool) string {
	if !modular {
		return digest(a[virtual])
	}
	data, _ := json.Marshal(a)
	return digest(data)
}

func readCache(dir, key string, modular bool) assembly {
	if !modular {
		if src := cachedAssembly(dir, key); src != nil {
			return assembly{virtual: src}
		}
		return nil
	}
	data, err := readRegular(filepath.Join(dir, generated, "overlay.json"))
	m, ok := parseManifest(data)
	if err != nil || !ok || m.Replace[virtual] == singleFile {
		return nil
	}
	files := assembly{}
	for path, file := range m.Replace {
		src, err := readRegular(filepath.Join(dir, file))
		if err != nil || file != blobPrefix+digest(src)+".go" {
			return nil
		}
		files[path] = src
	}
	if files.key(true) != key {
		return nil
	}
	return files
}

func ensureDir(path string) error {
	if err := os.Mkdir(path, 0755); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("expected directory %s", path)
	}
	return nil
}

// Keep the handle open through downstream go test/build. Never unlink the
// lock file: a new inode would allow a second writer. Exit releases the lock.
func lockProject(dir string) (*os.File, error) {
	base := filepath.Join(dir, ".nestix")
	if err := ensureDir(base); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(base, "generate.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := tryLock(f); err != nil {
		f.Close()
		return nil, fmt.Errorf("cannot lock project for generation (another Nestix command may be running): %w", err)
	}
	return f, nil
}

// WithAssembly holds the publication lock until the consuming Go command exits.
func WithAssembly(ctx context.Context, dir string, modular bool, warn func(string), run func(string, string) error) error {
	g, err := loadGraph(ctx, dir)
	if err != nil {
		return err
	}
	g.warn = warn
	files, err := g.renderFiles(nil, modular)
	if err != nil {
		return err
	}
	lock, err := lockProject(dir)
	if err != nil {
		return err
	}
	defer lock.Close()
	path, err := publishFiles(ctx, dir, files, os.DevNull, modular)
	if err != nil {
		return err
	}
	return run(dir, path)
}

func readRegular(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("expected regular file %s", path)
	}
	return os.ReadFile(path)
}

// Interrupted workers leave only these private staging files. Avoid recursive
// removal and preserve unknown directory contents.
func clearStages(base string) {
	entries, _ := os.ReadDir(base)
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), "stage-") {
			continue
		}
		dir := filepath.Join(base, e.Name())
		if b, err := readRegular(filepath.Join(dir, ".owner")); err != nil || string(b) != header {
			continue
		}
		for _, file := range []string{"assembly.go", "overlay.json", ".owner"} {
			os.Remove(filepath.Join(dir, file))
		}
		os.Remove(dir)
	}
}

// Immutable sources are safe to share across revisions. Only the overlay
// commits a modular revision. The default layout keeps its stable source path.
func publishFiles(ctx context.Context, dir string, files assembly, output string, modular bool) (string, error) {
	out := filepath.Join(dir, generated)
	for _, d := range []string{filepath.Join(dir, ".nestix"), out} {
		if err := ensureDir(d); err != nil {
			return "", err
		}
	}
	for path := range files {
		if _, err := os.Lstat(filepath.Join(dir, path)); !errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("cannot overlay existing %s", path)
		}
	}
	dst := filepath.Join(dir, singleFile)
	old, err := readRegular(dst)
	if err == nil && !bytes.HasPrefix(old, []byte(header)) {
		return "", fmt.Errorf("refusing to overwrite %s", dst)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	spec := filepath.Join(out, "overlay.json")
	prior, err := readRegular(spec)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	active, ok := parseManifest(prior)
	if prior != nil && !ok {
		return "", fmt.Errorf("refusing to overwrite %s", spec)
	}
	defer func() {
		cleanUnused(out, active)
		cleanModules(dir, active)
	}()
	if modular {
		if err := prepareModules(dir, files); err != nil {
			return "", err
		}
	}
	next := manifest{map[string]string{}}
	base := filepath.Join(dir, ".nestix")
	clearStages(base)
	stage, err := os.MkdirTemp(base, "stage-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stage)
	if err := os.WriteFile(filepath.Join(stage, ".owner"), []byte(header), 0600); err != nil {
		return "", err
	}
	rel := ".nestix/" + filepath.Base(stage) + "/"
	staged := filepath.Join(stage, "assembly.go")
	for path, src := range files {
		if !modular {
			err = os.WriteFile(staged, src, 0644)
			if err != nil {
				return "", err
			}

			next.Replace[path] = rel + "assembly.go"
			continue
		}
		file := blobPrefix + digest(src) + ".go"
		next.Replace[path] = file
		target := filepath.Join(dir, file)
		existing, err := readRegular(target)
		if errors.Is(err, os.ErrNotExist) {
			tmp := staged
			err := os.WriteFile(tmp, src, 0644)
			if err != nil {
				return "", err
			}
			if err = os.Rename(tmp, target); err != nil {
				os.Remove(tmp)
				return "", err
			}
		} else if err != nil || !bytes.Equal(existing, src) {
			return "", fmt.Errorf("invalid generated source %s", target)
		}
	}
	check := filepath.Join(stage, "overlay.json")
	err = os.WriteFile(check, next.bytes(), 0644)
	if err != nil {
		return "", err
	}

	cmd := exec.CommandContext(ctx, "go", "build", "-trimpath", "-mod=readonly", "-overlay="+rel+"overlay.json", "-o", output, ".")
	cmd.Dir = dir
	if log, err := cmd.CombinedOutput(); err != nil {
		detail := strings.TrimSpace(string(log))
		if detail == "" {
			return "", fmt.Errorf("validate assembly: %w", err)
		}
		if output != os.DevNull {
			return "", buildFailure{errors.New(detail)}
		}
		return "", fmt.Errorf("validate assembly: %w: %s", err, detail)
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if !modular {
		next.Replace[virtual] = singleFile
		if !bytes.Equal(prior, next.bytes()) {
			if err := os.WriteFile(check, next.bytes(), 0600); err != nil {
				return "", err
			}
		}
		if !bytes.Equal(old, files[virtual]) {
			if err := os.Rename(staged, dst); err != nil {
				return "", err
			}
		}
	}
	if !bytes.Equal(prior, next.bytes()) {
		if err := os.Rename(check, spec); err != nil {
			return "", err
		}
	}
	active = next
	if modular && old != nil {
		os.Remove(dst)
	}
	return filepath.Abs(spec)
}

// Recover orphaned blobs after an interrupted build. Never follow a path from
// the manifest for deletion or remove a modified or unrelated source.
func cleanUnused(out string, active manifest) {
	keep := map[string]bool{}
	for _, file := range active.Replace {
		keep[file] = true
	}
	entries, _ := os.ReadDir(out)
	for _, entry := range entries {
		name := entry.Name()
		if keep[generated+name] || !blobName.MatchString(name) {
			continue
		}
		path := filepath.Join(out, name)
		src, err := readRegular(path)
		if err == nil && bytes.HasPrefix(src, []byte(header)) && name == "node-"+digest(src)+".go" {
			os.Remove(path)
		}
	}
}

// go vet changes into the package directory even for overlay-only sources.
// Keep the directory real and the source virtual so one overlay still commits
// the entire graph. Only reclaim marked directories, never recursively.
func prepareModules(dir string, files assembly) error {
	if err := ensureDir(filepath.Join(dir, ".nestix/modules")); err != nil {
		return err
	}
	for path := range files {
		if path == virtual {
			continue
		}
		pkg := filepath.Dir(filepath.Join(dir, path))
		marker := filepath.Join(pkg, ".owner")
		if err := ensureDir(pkg); err != nil {
			return err
		}
		entries, err := os.ReadDir(pkg)
		if err != nil {
			return err
		}
		// An interrupted mkdir or cleanup can leave an empty package directory.
		if len(entries) == 0 {
			if err := os.WriteFile(marker, []byte(header), 0644); err != nil {
				return err
			}
			continue
		}
		if data, err := readRegular(marker); len(entries) != 1 || err != nil || string(data) != header {
			return fmt.Errorf("unmanaged module directory %s", pkg)
		}
	}
	return nil
}

func cleanModules(dir string, active manifest) {
	base := filepath.Join(dir, ".nestix/modules")
	if info, err := os.Lstat(base); err != nil || !info.IsDir() {
		return
	}
	entries, _ := os.ReadDir(base)
	for _, entry := range entries {
		path := ".nestix/modules/" + entry.Name() + "/assembly.go"
		if !entry.IsDir() || !leafPath.MatchString(path) || active.Replace[path] != "" {
			continue
		}
		pkg := filepath.Join(base, entry.Name())
		marker := filepath.Join(pkg, ".owner")
		if data, err := readRegular(marker); err == nil && string(data) == header {
			if contents, err := os.ReadDir(pkg); err == nil && len(contents) == 1 {
				os.Remove(marker)
				os.Remove(pkg)
			}
		}
	}
}
