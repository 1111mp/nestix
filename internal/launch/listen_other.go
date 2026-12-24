//go:build !unix && !windows && !ginapp_relay

package launch

import (
	"context"
	"errors"
	"net"
	"os"
)

var errUnsupported = errors.New("ginapp dev requires Unix socket passing")

func DevSocket() (net.Conn, *os.File, error) { return nil, nil, errUnsupported }
func SendListener(net.Conn, *os.File) error  { return errUnsupported }
func Listen(ctx context.Context, addr string) (net.Listener, error) {
	var cfg net.ListenConfig
	return cfg.Listen(ctx, "tcp", addr)
}
