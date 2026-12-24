// Package cli drives compilation from the consumer project root.
package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/1111mp/gin-app/internal/compiler"
	"github.com/1111mp/gin-app/internal/launch"
)

func Run(args []string, version string) error {
	if len(args) == 0 {
		return usage()
	}
	switch args[0] {
	case "new":
		if len(args) != 2 {
			return usage()
		}
		return newProject(args[1], version)
	case "g":
		if len(args) != 3 || args[1] != "module" {
			return usage()
		}
		return newModule(args[2], version)
	case "dev":
		if len(args) > 2 || len(args) == 2 && args[1] != "--watch=poll" {
			return usage()
		}
		return dev(version, len(args) == 2)
	case "generate", "test", "build":
		if len(args) != 1 {
			return usage()
		}
	case launch.Command:
		if !launch.Forwarded() {
			return usage()
		}
	default:
		return usage()
	}
	if err := preflight(version); err != nil {
		return err
	}
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	overlay, err := compiler.Generate(dir)
	if err != nil {
		return err
	}
	switch args[0] {
	case "generate":
		return nil
	case "test":
		return goCommand(context.Background(), "test", overlay, "-count=1", "./...")
	case "build":
		_, err := build(overlay, "bin", filepath.Base(dir))
		return err
	default:
		path, err := build(overlay, filepath.Join(".ginapp", "cache"), "app")
		if err != nil {
			return err
		}
		return launch.Exec(path, args[1:], os.Environ())
	}
}

func usage() error {
	return errors.New("usage: ginapp new NAME | g module NAME | dev [--watch=poll] | generate | test | build")
}

func goCommand(ctx context.Context, action, overlay string, args ...string) error {
	cmd := exec.CommandContext(ctx, "go", append([]string{action, "-trimpath", "-mod=readonly", "-overlay=" + overlay}, args...)...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("go %s: %w", action, err)
	}
	return nil
}

// Stage on the destination filesystem so a failed link leaves the old binary intact.
func build(overlay, dir, name string) (string, error) {
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if err := os.Mkdir(dir, 0755); err != nil && !errors.Is(err, os.ErrExist) {
		return "", err
	}
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
		return "", fmt.Errorf("expected directory %s", dir)
	}
	stage, err := os.MkdirTemp(dir, ".build-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stage)
	file := filepath.Join(stage, name)
	if err := goCommand(context.Background(), "build", overlay, "-o", file, "."); err != nil {
		return "", err
	}
	dst := filepath.Join(dir, name)
	return dst, os.Rename(file, dst)
}
