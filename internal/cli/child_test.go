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
	if c, err := start(ctx, file); c != nil || err == nil || !strings.Contains(err.Error(), "exit status 7") {
		t.Fatal(c, err)
	}
	write("echo 127.0.0.1:1234 >&3\nexec /bin/sleep 30")
	c, err := start(ctx, file)
	if err != nil {
		t.Fatal(err)
	}
	c.stop()
	if c.cmd.ProcessState == nil {
		t.Fatal("child was not reaped")
	}
}
