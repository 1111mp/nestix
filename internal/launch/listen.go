package launch

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"strconv"
	"sync/atomic"
	"time"
)

// Status reports the actual bound address or a listen error to the dev CLI.
type Status struct {
	Addr   string
	Routes map[string]string
	Error  string
}

// Access contains only the matched template, never the raw URL or request data.
type Access struct {
	Method, Pattern string
	Status          int
	Elapsed         time.Duration
}

// Development sends one startup status followed by access records.
// os.File serializes each complete JSON line across concurrent requests.
type Development struct {
	Routes map[string]string
	pipe   atomic.Pointer[os.File]
}

func (d *Development) Record(a Access) {
	pipe := d.pipe.Load()
	if pipe == nil {
		return
	}
	line, err := json.Marshal(a)
	if err == nil {
		_, _ = pipe.Write(append(line, '\n'))
	}
}

func (d *Development) Close() {
	if d != nil {
		if pipe := d.pipe.Swap(nil); pipe != nil {
			pipe.Close()
		}
	}
}

// Supervised reports whether the dev supervisor provided a readiness channel.
func Supervised() bool { return os.Getenv(Marker) == "dev" && os.Getenv(ReadyMarker) != "" }

// The supervisor owns the write end of stdin. EOF also covers parent death.
func WatchParent(stop func()) {
	if Supervised() {
		go func() { var b [1]byte; os.Stdin.Read(b[:]); stop() }()
	}
}

func Listen(ctx context.Context, addr string, dev *Development) (net.Listener, error) {
	var cfg net.ListenConfig
	if !Supervised() {
		return cfg.Listen(ctx, "tcp", addr)
	}
	fd, err := strconv.ParseUint(os.Getenv(ReadyMarker), 10, strconv.IntSize)
	if err != nil {
		return nil, err
	}
	os.Unsetenv(ReadyMarker)
	ready := os.NewFile(uintptr(fd), "nestix-ready")
	defer func() {
		if dev == nil || dev.pipe.Load() != ready {
			ready.Close()
		}
	}()
	enc := json.NewEncoder(ready)
	ln, err := cfg.Listen(ctx, "tcp", addr)
	if err != nil {
		_ = enc.Encode(Status{Error: err.Error()})
		return nil, err
	}
	status := Status{Addr: ln.Addr().String()}
	if dev != nil {
		status.Routes = dev.Routes
	}
	if err = enc.Encode(status); err != nil {
		ln.Close()
		return nil, err
	}
	if dev != nil {
		dev.pipe.Store(ready)
	}
	return ln, nil
}
