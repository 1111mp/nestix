package cli

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/1111mp/gin-app/internal/launch"
)

// Re-exec the test binary so Windows exercises the real inherited handle and
// shutdown pipe too. Register WatchParent before Listen consumes ReadyMarker.
func TestMain(m *testing.M) {
	mode := os.Getenv("GINAPP_TEST_CHILD")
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
		ln, _ := launch.Listen(context.Background(), mode)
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
	t.Setenv("GINAPP_TEST_CHILD", "exit")
	if c, err := start(t.Context(), file, 5*time.Second); c != nil || err == nil || !strings.Contains(err.Error(), "before listening (code 7)") {
		t.Fatal(c, err)
	}
	t.Setenv("GINAPP_TEST_CHILD", "timeout")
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
		t.Setenv("GINAPP_TEST_CHILD", addr)
		c, err := start(t.Context(), file, 5*time.Second)
		if addr == "127.0.0.1:0" {
			if err != nil {
				t.Fatal(err)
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
