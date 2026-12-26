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
	"time"

	"github.com/1111mp/nestix/internal/compiler"
	"github.com/1111mp/nestix/internal/launch"
	"github.com/spf13/cobra"
)

func Run(args []string, version string) error {
	// The private handoff carries the application's argv, including flags like
	// --help. Never register it for public help, suggestions or completion.
	if len(args) > 0 && args[0] == launch.Command {
		if !launch.Forwarded() {
			return usageError(newRoot(version), errors.New("unknown command"))
		}
		return withAssembly(context.Background(), version, func(_, overlay string) error {
			path, err := build(overlay, filepath.Join(".nestix", "cache"), "app")
			if err != nil {
				return err
			}
			return launch.Exec(path, args[1:], os.Environ())
		})
	}
	root := newRoot(version)
	// A nil argument slice tells Cobra to read os.Args instead.
	root.SetArgs(append([]string{}, args...))
	return root.Execute()
}

func usageError(cmd *cobra.Command, err error) error {
	if cmd.HasAvailableSubCommands() {
		return fmt.Errorf("%w\nusage: %s [command] (see %s --help)", err, cmd.CommandPath(), cmd.CommandPath())
	}
	return fmt.Errorf("%w\nusage: %s", err, cmd.UseLine())
}

func withUsage(validate cobra.PositionalArgs) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if err := validate(cmd, args); err != nil {
			return usageError(cmd, err)
		}
		return nil
	}
}

func missingCommand(cmd *cobra.Command, _ []string) error {
	return usageError(cmd, errors.New("a subcommand is required"))
}

func newRoot(version string) *cobra.Command {
	root := &cobra.Command{
		Version: version,
		Use:     "nestix",
		Short:   "Create, develop and build Nestix projects",
		Long: `Nestix CLI

Quick Start:
  nestix new nestix-app
  cd nestix-app
  nestix dev`,
		Example: "  nestix g module users\n  nestix test\n  nestix build",
		Args:    withUsage(cobra.NoArgs), RunE: missingCommand,
		SilenceUsage: true, SilenceErrors: true,
	}
	installHelp(root)
	root.SetFlagErrorFunc(usageError)
	root.CompletionOptions.DisableDefaultCmd = true
	group := &cobra.Command{
		Use: "g", Short: "Scaffold a new project component",
		Example: "  nestix g module users",
		Args:    withUsage(cobra.NoArgs), RunE: missingCommand,
	}
	group.AddCommand(&cobra.Command{
		Use: "module NAME", Short: "Create a module under internal/ using a lowercase Go package name",
		Example: "  nestix g module users",
		Args:    withUsage(cobra.ExactArgs(1)),
		RunE:    func(_ *cobra.Command, args []string) error { return newModule(args[0], version) },
	})
	var poll bool
	var timeout time.Duration
	develop := &cobra.Command{
		Use: "dev", Short: "Run the application and rebuild on changes",
		Example: "  nestix dev\n  nestix dev --watch=poll",
		Args:    withUsage(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, _ []string) error {
			if timeout <= 0 {
				return usageError(cmd, errors.New("--ready-timeout must be positive"))
			}
			return dev(version, poll, timeout)
		},
	}
	develop.Flags().DurationVar(&timeout, "ready-timeout", 32*time.Second, "maximum wait for application readiness")
	develop.Flags().Func("watch", "use `poll` instead of filesystem events", func(value string) error {
		if value != "poll" || poll {
			return errors.New("expected --watch=poll at most once")
		}
		poll = true
		return nil
	})
	root.AddCommand(group, develop, &cobra.Command{
		Use: "new NAME", Short: "Create a project in a new directory",
		Example: "  nestix new nestix-app",
		Args:    withUsage(cobra.ExactArgs(1)),
		RunE:    func(_ *cobra.Command, args []string) error { return newProject(args[0], version) },
	})
	assemblyCommand := func(name, short string, run func(dir, overlay string) error) *cobra.Command {
		return &cobra.Command{
			Use: name, Short: short, Example: "  nestix " + name, Args: withUsage(cobra.NoArgs),
			RunE: func(cmd *cobra.Command, _ []string) error {
				if expected := os.Getenv(devGenerator); name == "generate" && expected != "" {
					return generateForDev(version, expected)
				}
				if err := withAssembly(cmd.Context(), version, run); err != nil {
					return err
				}
				completed(name)
				return nil
			},
		}
	}
	root.AddCommand(
		assemblyCommand("generate", "Regenerate application wiring in .nestix/", func(_, _ string) error { return nil }),
		assemblyCommand("test", "Generate the assembly and run all project tests", func(_, overlay string) error {
			return goCommand(context.Background(), "test", overlay, "-count=1", "./...")
		}),
		assemblyCommand("build", "Build the application in bin/", func(dir, overlay string) error {
			_, err := build(overlay, "bin", filepath.Base(dir))
			return err
		}),
	)
	root.InitDefaultHelpCmd()
	help, _, _ := root.Find([]string{"help"})
	help.Example = "  nestix help g module"
	return root
}

func withAssembly(ctx context.Context, version string, run func(dir, overlay string) error) error {
	if err := checkVersion(ctx, version); err != nil {
		return err
	}
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	overlay, err := compiler.GenerateContext(ctx, dir, func(msg string) { printDiagnostics(msg + "\n") })
	if err != nil {
		return err
	}
	return run(dir, overlay)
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
