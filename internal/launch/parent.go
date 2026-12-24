//go:build !windows && !ginapp_relay

package launch

// Unix supervisors use SIGTERM.
func WatchParent(stop func()) {}
