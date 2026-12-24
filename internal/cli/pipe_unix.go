//go:build !windows

package cli

import (
	"os"
	"os/exec"
)

// ExtraFiles starts at descriptor 3.
func inheritStatus(cmd *exec.Cmd, w *os.File) (uintptr, error) {
	cmd.ExtraFiles = []*os.File{w}
	return 3, nil
}
