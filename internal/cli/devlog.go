package cli

import (
	"fmt"
	"log"
	"os"
	"time"

	"github.com/fatih/color"
	"github.com/mattn/go-isatty"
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

var output = log.New(color.Error, "", 0)

func status(style color.Attribute, category, format string, args ...any) {
	stamp := time.Now().Format("[15:04:05]")
	tag := "[" + category + "]"
	if terminalColors(os.Stderr) {
		stamp = paint(color.FgHiBlack, stamp)
		tag = paint(style, tag)
	}
	output.Println(stamp, tag, fmt.Sprintf(format, args...))
}

func logHTTP(method, pattern string, code int, elapsed time.Duration) {
	if pattern == "" {
		pattern = "<unmatched>"
	}
	status(color.FgCyan, "HTTP", "%s %s %s %s", method, pattern, statusText(code, terminalColors(os.Stderr)), elapsed)
}

func statusText(code int, colors bool) string {
	text := fmt.Sprint(code)
	if !colors {
		return text
	}
	style := color.FgCyan
	switch code / 100 {
	case 2:
		style = color.FgGreen
	case 4:
		style = color.FgYellow
	case 5:
		style = color.FgRed
	}
	return paint(style, text)
}
