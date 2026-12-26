package cli

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/1111mp/nestix/internal/launch"
)

// Re-exec the test binary so Windows exercises the real inherited handle and
// shutdown pipe too. Register WatchParent before Listen consumes ReadyMarker.
func TestMain(m *testing.M) {
	mode := os.Getenv("NESTIX_TEST_CHILD")
	if mode == "" || os.Getenv(launch.ReadyMarker) == "" {
		os.Exit(m.Run())
	}
	switch mode {
	case "exit":
		os.Exit(7)
	case "timeout":
		time.Sleep(30 * time.Second)
	default:
		done := make(chan struct{})
		launch.WatchParent(func() { close(done) })
		// The complete inventory can exceed the old 4 KiB handshake.
		dev := &launch.Development{Routes: map[string]string{"/large": strings.Repeat("x", 8192)}}
		defer dev.Close()
		ln, _ := launch.Listen(context.Background(), mode, dev)
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			os.Exit(8)
		}
		if ln != nil {
			ln.Close()
		}
		if err := os.WriteFile(os.Getenv("STOPPED"), nil, 0600); err != nil {
			panic(err)
		}
	}
}

func TestChildHandshake(t *testing.T) {
	file, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("NESTIX_TEST_CHILD", "exit")
	if c, err := start(t.Context(), file, 5*time.Second); c != nil || err == nil || !strings.Contains(err.Error(), "before listening (code 7)") {
		t.Fatal(c, err)
	}
	t.Setenv("NESTIX_TEST_CHILD", "timeout")
	if c, err := start(t.Context(), file, 100*time.Millisecond); c != nil || err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatal(c, err)
	}
}

func TestChildReadinessAndStop(t *testing.T) {
	file, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	occupied, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer occupied.Close()
	t.Setenv("STOPPED", filepath.Join(t.TempDir(), "stopped"))
	for _, addr := range []string{"127.0.0.1:0", occupied.Addr().String()} {
		t.Setenv("NESTIX_TEST_CHILD", addr)
		c, err := start(t.Context(), file, 5*time.Second)
		if addr == "127.0.0.1:0" {
			if err != nil {
				t.Fatal(err)
			}
			if len(c.routes["/large"]) != 8192 {
				c.stop()
				t.Fatal("incomplete route inventory")
			}
			conn, err := net.DialTimeout("tcp", c.addr, time.Second)
			c.stop()
			if err != nil {
				t.Fatal(err)
			}
			conn.Close()
		} else if c != nil || err == nil || !strings.Contains(err.Error(), addr) {
			c.stop()
			t.Fatal(c, err)
		}
		if err := os.Remove(os.Getenv("STOPPED")); err != nil {
			t.Fatal("child did not finish cleanup", err)
		}
	}
}
