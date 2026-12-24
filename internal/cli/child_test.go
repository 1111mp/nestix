//go:build unix && !ginapp_relay

package cli

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/1111mp/gin-app/internal/launch"
)

func TestChildHandshake(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	file := filepath.Join(t.TempDir(), "child")
	write := func(script string) {
		t.Helper()
		if err := os.WriteFile(file, []byte("#!/bin/sh\n"+script+"\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	write("exit 7")
	if c, err := start(ctx, file, nil, time.Second); c != nil || err == nil || !strings.Contains(err.Error(), "exit status 7") {
		t.Fatal(c, err)
	}
	write("exec /bin/sleep 30")
	if c, err := start(ctx, file, nil, 100*time.Millisecond); c != nil || err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatal(c, err)
	}
}

// Lose readiness after the candidate has already received the socket.
// Its duplicate must be disposable without interrupting the old accept queue.
func TestCancelDuringHandoff(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	const addr = "127.0.0.1:0"
	ln, err := reserve(ctx, addr, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	live := &child{addr: addr, listener: ln}
	parent, peer, err := launch.DevSocket()
	if err != nil {
		t.Fatal(err)
	}
	defer parent.Close()
	defer peer.Close()
	next := new(child)
	done := make(chan error, 1)
	go func() { done <- next.handoff(ctx, parent, live) }()
	if err := json.NewEncoder(peer).Encode(addr); err != nil {
		t.Fatal(err)
	}
	// A normal read discards the ancillary descriptor. Never acknowledge it.
	if _, err := io.ReadFull(peer, make([]byte, 1)); err != nil {
		t.Fatal(err)
	}
	cancel()
	if err := <-done; err == nil {
		t.Fatal("cancelled handoff succeeded")
	}
	next.listener.Close()
	if ln.Addr().String() != next.listener.Addr().String() {
		t.Fatal("listener was not reused")
	}
	deadline := time.Now().Add(time.Second)
	ln.SetDeadline(deadline)
	conn, err := net.DialTimeout("tcp", ln.Addr().String(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	accepted, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	accepted.Close()
}
