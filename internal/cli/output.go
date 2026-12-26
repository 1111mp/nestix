package cli

import (
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"

	"github.com/fatih/color"
	"github.com/spf13/cobra"
)

// Let Cobra compute column widths before adding escape sequences.
func installHelp(root *cobra.Command) {
	plain := root.HelpFunc()
	root.SetHelpFunc(func(cmd *cobra.Command, args []string) {
		out := cmd.OutOrStdout()
		if out != os.Stdout || !terminalColors(os.Stdout) {
			plain(cmd, args)
			return
		}
		var buf strings.Builder
		cmd.SetOut(&buf)
		defer cmd.SetOut(out)
		plain(cmd, args)
		fmt.Fprint(color.Output, styledHelp(buf.String()))
	})
}

var usageToken = regexp.MustCompile(`[a-z]+|NAME|\[[^]]+\]`)
var helpFlag = regexp.MustCompile(`--?[a-z][a-z-]*`)

func styledHelp(text string) string {
	lines := strings.Split(text, "\n")
	section := ""
	for i, line := range lines {
		switch {
		case strings.HasSuffix(line, ":"):
			section = line
			lines[i] = paint(color.Bold, line)
		case line == "":
			section = ""
		case section == "Quick Start:" || section == "Examples:":
			lines[i] = paint(color.FgCyan, line)
		case section == "Available Commands:":
			command, _, _ := strings.Cut(strings.TrimSpace(line), " ")
			lines[i] = strings.Replace(line, command, paint(color.FgCyan, command), 1)
		case section == "Usage:":
			lines[i] = usageToken.ReplaceAllStringFunc(line, func(token string) string {
				if token == "NAME" || token[0] == '[' {
					return paint(color.FgYellow, token)
				}
				return paint(color.FgCyan, token)
			})
		case section == "Flags:":
			lines[i] = helpFlag.ReplaceAllStringFunc(line, func(s string) string { return paint(color.FgYellow, s) })
		}
	}
	return strings.Join(lines, "\n")
}

func label(f *os.File, style color.Attribute, text string) string {
	if terminalColors(f) {
		return paint(style, text)
	}
	return text
}

// PrintError keeps source positions and multiline diagnostics intact.
func PrintError(err error) {
	fmt.Fprintln(color.Error, label(os.Stderr, color.FgRed, "nestix:"), err)
}

func resolving() {
	fmt.Fprintln(color.Output, label(os.Stdout, color.FgCyan, "Resolving"), "dependencies (go mod tidy)...")
}

func created(dir, next string) {
	fmt.Fprintln(color.Output, label(os.Stdout, color.FgGreen, "Created"), dir)
	fmt.Fprintln(color.Output)
	fmt.Fprintln(color.Output, label(os.Stdout, color.Bold, "Next steps:"))
	fmt.Fprintln(color.Output, next)
}

func completed(command string) {
	var out io.Writer = color.Error
	stream := os.Stderr
	if command == "generate" {
		out, stream = color.Output, os.Stdout
	}
	fmt.Fprintln(out, label(stream, color.FgGreen, "Success:"), "nestix", command)
}

func printDiagnostics(text string) {
	if terminalColors(os.Stderr) {
		text = strings.ReplaceAll(text, ": warning: ", ": "+paint(color.FgYellow, "warning:")+" ")
	}
	fmt.Fprint(color.Error, text)
}

func info(format string, args ...any)    { status(color.FgCyan, "Dev", format, args...) }
func warn(format string, args ...any)    { status(color.FgYellow, "Warning", format, args...) }
func failure(format string, args ...any) { status(color.FgRed, "Error", format, args...) }
