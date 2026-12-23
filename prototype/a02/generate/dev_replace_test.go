package generate_test

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// A directory moved into place can have the same path and contents but a
// different inode. The next in-place write must reach the new watch.
func TestDevReplaceTree(t *testing.T) {
	d := fixture(t)
	bad := strings.Replace(base+get, "@GET", "@POTS", 1)
	d.write(t, handler, bad)
	for _, file := range []string{handler, module, "internal/users/use.go"} {
		d.write(t, ".next/"+file, d.read(t, file))
	}
	cmd := exec.Command(cli, "dev")
	cmd.Dir = string(d)
	cmd.Env = append(os.Environ(), "GOWORK=off")
	r, err := cmd.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = cmd.Process.Signal(syscall.SIGTERM)
		if err := cmd.Wait(); err != nil {
			t.Error(err)
		}
	}()
	lines := make(chan string, 64)
	go func() {
		defer close(lines)
		scanner := bufio.NewScanner(r)
		for scanner.Scan() {
			lines <- scanner.Text()
		}
	}()
	expect := func(version string) {
		t.Helper()
		timeout := time.NewTimer(10 * time.Second)
		defer timeout.Stop()
		for {
			select {
			case line, ok := <-lines:
				if !ok {
					t.Fatal("dev exited unexpectedly")
				}
				t.Log(line)
				if strings.Contains(line, "not listening") {
					require(t, line, version+" generate:", "@POTS")
					return
				}
			case <-timeout.C:
				t.Fatalf("missing diagnostic for %s", version)
			}
		}
	}
	rename := func(from, to string) {
		t.Helper()
		if err := os.Rename(filepath.Join(string(d), from), filepath.Join(string(d), to)); err != nil {
			t.Fatal(err)
		}
	}
	expect("v1")
	rename("internal", ".old")
	rename(".next/internal", "internal")
	// Allow the equal-content replacement to settle before changing only
	// the nested file. A pending parent event would mask a stale watch.
	time.Sleep(500 * time.Millisecond)
	d.write(t, handler, bad+"\n")
	expect("v2")
	d.write(t, ".save", bad)
	rename(".save", handler)
	expect("v3")
	d.write(t, handler, bad+"\n")
	expect("v4")
}
