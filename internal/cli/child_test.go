//go:build unix

package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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
	if c, err := start(ctx, file, time.Second); c != nil || err == nil || !strings.Contains(err.Error(), "exit status 7") {
		t.Fatal(c, err)
	}
	write("exec /bin/sleep 30")
	if c, err := start(ctx, file, 100*time.Millisecond); c != nil || err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatal(c, err)
	}
}

func TestChildReadinessAndStop(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	dir := t.TempDir()
	file := filepath.Join(dir, "child")
	t.Setenv("STOPPED", filepath.Join(dir, "stopped"))
	for _, tc := range []struct {
		status  string
		success bool
	}{
		{`{"Addr":"127.0.0.1:1234"}`, true},
		{`{"Error":"bind failed"}`, false},
	} {
		script := "#!/bin/sh\necho '" + tc.status + "' >&3\nread -r unused || echo stopped > \"$STOPPED\"\n"
		if err := os.WriteFile(file, []byte(script), 0700); err != nil {
			t.Fatal(err)
		}
		c, err := start(ctx, file, time.Second)
		if tc.success {
			if err != nil {
				t.Fatal(err)
			}
			c.stop()
			if c.addr != "127.0.0.1:1234" {
				t.Fatal(c.addr)
			}
		} else if c != nil || err == nil || err.Error() != "bind failed" {
			c.stop()
			t.Fatal(c, err)
		}
		if err := os.Remove(os.Getenv("STOPPED")); err != nil {
			t.Fatal("child did not finish cleanup", err)
		}
	}
}
