package cli

import (
	"fmt"
	"log"
	"os"
	"time"

	"github.com/fatih/color"
	"github.com/mattn/go-isatty"
)

// fatih/color defaults to stdout detection. Dev status goes to stderr,
// which may be redirected independently of the application.
func terminalColors(f *os.File) bool {
	_, disabled := os.LookupEnv("NO_COLOR")
	return !disabled && os.Getenv("TERM") != "dumb" && (isatty.IsTerminal(f.Fd()) || isatty.IsCygwinTerminal(f.Fd()))
}

var statusLog = log.New(color.Error, "", 0)

func status(style color.Attribute, format string, args ...any) {
	stamp, message := time.Now().Format("[15:04:05]"), fmt.Sprintf(format, args...)
	if terminalColors(os.Stderr) {
		gray, tone := color.New(color.FgHiBlack), color.New(style)
		gray.EnableColor()
		tone.EnableColor()
		stamp, message = gray.Sprint(stamp), tone.Sprint(message)
	}
	statusLog.Println(stamp, message)
}

func info(format string, args ...any)    { status(color.FgCyan, format, args...) }
func success(format string, args ...any) { status(color.FgGreen, format, args...) }
func warn(format string, args ...any)    { status(color.FgYellow, format, args...) }
func failure(format string, args ...any) { status(color.FgRed, format, args...) }
