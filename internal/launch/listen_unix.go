//go:build unix && !ginapp_relay

package launch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"syscall"
)

// DevSocket creates a private control channel. Only the child end is inherited.
func DevSocket() (net.Conn, *os.File, error) {
	pair, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
	if err != nil {
		return nil, nil, err
	}
	syscall.CloseOnExec(pair[0])
	syscall.CloseOnExec(pair[1])
	parent := os.NewFile(uintptr(pair[0]), "ginapp-supervisor")
	defer parent.Close()
	child := os.NewFile(uintptr(pair[1]), "ginapp-ready")
	conn, err := net.FileConn(parent)
	if err != nil {
		child.Close()
		return nil, nil, err
	}
	return conn, child, nil
}

// SendListener duplicates the TCP socket into the candidate without closing
// the current server's accept queue or proxying HTTP requests.
func SendListener(conn net.Conn, file *os.File) error {
	// File.Fd can put the shared socket into blocking mode.
	raw, err := file.SyscallConn()
	if err != nil {
		return err
	}
	var sendErr error
	if err := raw.Control(func(fd uintptr) {
		_, _, sendErr = conn.(*net.UnixConn).WriteMsgUnix([]byte{1}, syscall.UnixRights(int(fd)), nil)
	}); err != nil {
		return err
	}
	return sendErr
}

func receiveListener(conn *net.UnixConn) (net.Listener, error) {
	var tag [1]byte
	rights := make([]byte, syscall.CmsgSpace(4))
	n, oob, _, _, err := conn.ReadMsgUnix(tag[:], rights)
	if err != nil {
		return nil, err
	}
	if n != 1 || oob == 0 {
		return nil, errors.New("missing dev listener")
	}
	messages, err := syscall.ParseSocketControlMessage(rights[:oob])
	if err != nil || len(messages) != 1 {
		return nil, errors.New("invalid dev control message")
	}
	fds, err := syscall.ParseUnixRights(&messages[0])
	if err != nil {
		return nil, err
	}
	if len(fds) != 1 {
		for _, fd := range fds {
			syscall.Close(fd)
		}
		return nil, errors.New("expected one dev listener")
	}
	syscall.CloseOnExec(fds[0])
	f := os.NewFile(uintptr(fds[0]), "ginapp-listener")
	defer f.Close()
	return net.FileListener(f)
}

// Listen runs in the final Fx start hook. In dev, wait for the supervisor
// to accept readiness before allowing this process to accept any traffic.
func Listen(ctx context.Context, addr string) (net.Listener, error) {
	if os.Getenv(ReadyMarker) != "socket" || os.Getenv(Marker) != "dev" {
		var cfg net.ListenConfig
		return cfg.Listen(ctx, "tcp", addr)
	}
	os.Unsetenv(ReadyMarker)
	f := os.NewFile(3, "ginapp-ready")
	defer f.Close()
	conn, err := net.FileConn(f)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	if deadline, ok := ctx.Deadline(); ok {
		conn.SetDeadline(deadline)
	}
	if err := json.NewEncoder(conn).Encode(addr); err != nil {
		return nil, err
	}
	ln, err := receiveListener(conn.(*net.UnixConn))
	if err != nil {
		return nil, fmt.Errorf("receive listener: %w", err)
	}
	var ack [1]byte
	if _, err = conn.Write([]byte{1}); err == nil {
		_, err = io.ReadFull(conn, ack[:])
	}
	if err != nil || ack[0] != 1 {
		ln.Close()
		return nil, errors.New("dev handoff cancelled")
	}
	return ln, nil
}
