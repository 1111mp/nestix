//go:build unix

package launch

import "syscall"

// Exec preserves the foreground PID, signal handling and exit status.
func Exec(path string, args, env []string) error {
	return syscall.Exec(path, append([]string{path}, args...), env)
}
