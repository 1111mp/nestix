//go:build windows || ginapp_relay

package launch

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"strconv"
)

// RelayReady travels over an inherited, private pipe. Only the CLI binds
// the requested address. The child always serves on a loopback port.
type RelayReady struct {
	Addr string
	Port int
}

func relay() bool { return os.Getenv(Marker) == "dev" && os.Getenv(ReadyMarker) != "" }

// The supervisor owns the write end of stdin. EOF also covers parent death.
func WatchParent(stop func()) {
	if relay() {
		go func() { var b [1]byte; os.Stdin.Read(b[:]); stop() }()
	}
}

func Listen(ctx context.Context, addr string) (net.Listener, error) {
	var cfg net.ListenConfig
	if !relay() {
		return cfg.Listen(ctx, "tcp", addr)
	}
	fd, err := strconv.ParseUint(os.Getenv(ReadyMarker), 10, strconv.IntSize)
	if err != nil {
		return nil, err
	}
	os.Unsetenv(ReadyMarker)
	ready := os.NewFile(uintptr(fd), "ginapp-ready")
	defer ready.Close()
	ln, err := cfg.Listen(ctx, "tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	if err = json.NewEncoder(ready).Encode(RelayReady{Addr: addr, Port: ln.Addr().(*net.TCPAddr).Port}); err != nil {
		ln.Close()
		return nil, err
	}
	return ln, nil
}
