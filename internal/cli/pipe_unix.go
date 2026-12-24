//go:build unix && ginapp_relay

package cli

import (
	"os"
	"os/exec"
)

// Exercise the relay on Unix without needing Windows handle inheritance.
func inheritStatus(cmd *exec.Cmd, w *os.File) (uintptr, error) {
	cmd.ExtraFiles = []*os.File{w}
	return 3, nil
}
