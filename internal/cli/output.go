package cli

import (
	"fmt"
	"io"
	"log"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/fatih/color"
	"github.com/mattn/go-isatty"
	"github.com/spf13/cobra"
)

// fatih/color defaults to stdout detection. Each stream can be redirected
// independently, so enable individual styles without changing global state.
func terminalColors(f *os.File) bool {
	return os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb" &&
		(isatty.IsTerminal(f.Fd()) || isatty.IsCygwinTerminal(f.Fd()))
}

func paint(style color.Attribute, text string) string {
	tone := color.New(style)
	tone.EnableColor()
	return tone.Sprint(text)
}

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

var statusLog = log.New(color.Error, "", 0)

func status(style color.Attribute, format string, args ...any) {
	stamp, message := time.Now().Format("[15:04:05]"), fmt.Sprintf(format, args...)
	if terminalColors(os.Stderr) {
		stamp = paint(color.FgHiBlack, stamp)
		// Keep addresses and other dynamic details in the default foreground.
		head, _, _ := strings.Cut(message, " ")
		message = paint(style, head) + message[len(head):]
	}
	statusLog.Println(stamp, message)
}

func info(format string, args ...any)    { status(color.FgCyan, format, args...) }
func success(format string, args ...any) { status(color.FgGreen, format, args...) }
func warn(format string, args ...any)    { status(color.FgYellow, format, args...) }
func failure(format string, args ...any) { status(color.FgRed, format, args...) }
