package launch

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"strconv"
)

// Status reports the actual bound address or a listen error to the dev CLI.
type Status struct {
	Addr  string
	Error string
}

func supervised() bool { return os.Getenv(Marker) == "dev" && os.Getenv(ReadyMarker) != "" }

// The supervisor owns the write end of stdin. EOF also covers parent death.
func WatchParent(stop func()) {
	if supervised() {
		go func() { var b [1]byte; os.Stdin.Read(b[:]); stop() }()
	}
}

func Listen(ctx context.Context, addr string) (net.Listener, error) {
	var cfg net.ListenConfig
	if !supervised() {
		return cfg.Listen(ctx, "tcp", addr)
	}
	fd, err := strconv.ParseUint(os.Getenv(ReadyMarker), 10, strconv.IntSize)
	if err != nil {
		return nil, err
	}
	os.Unsetenv(ReadyMarker)
	ready := os.NewFile(uintptr(fd), "ginapp-ready")
	defer ready.Close()
	enc := json.NewEncoder(ready)
	ln, err := cfg.Listen(ctx, "tcp", addr)
	if err != nil {
		_ = enc.Encode(Status{Error: err.Error()})
		return nil, err
	}
	if err = enc.Encode(Status{Addr: ln.Addr().String()}); err != nil {
		ln.Close()
		return nil, err
	}
	return ln, nil
}
