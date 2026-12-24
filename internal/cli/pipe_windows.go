package cli

import (
	"os"
	"os/exec"
	"syscall"
)

// ExtraFiles isn't available on Windows. Pass just the status writer.
func inheritStatus(cmd *exec.Cmd, w *os.File) (uintptr, error) {
	h := syscall.Handle(w.Fd())
	if err := syscall.SetHandleInformation(h, syscall.HANDLE_FLAG_INHERIT, syscall.HANDLE_FLAG_INHERIT); err != nil {
		return 0, err
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{AdditionalInheritedHandles: []syscall.Handle{h}}
	return uintptr(h), nil
}
