package nestix

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

// Run Listen in a separate process so real termination signals cannot affect
// the test runner. Keep one response open until the parent releases it.
func TestApplicationListenSignals(t *testing.T) {
	if os.Getenv("NESTIX_TEST_SIGNAL_CHILD") == "1" {
		assembly = []NodeV1{}
		release := make(chan struct{})
		go func() { bufio.NewReader(os.Stdin).ReadString('\n'); close(release) }()
		observed := make(chan os.Signal, 1)
		signal.Notify(observed, os.Interrupt, syscall.SIGTERM)
		defer signal.Stop(observed)
		go func() { <-observed; fmt.Println("SIGNAL") }()
		a := New(Module{})
		a.Use(func(c *gin.Context) {
			c.Status(http.StatusOK)
			io.WriteString(c.Writer, "start")
			c.Writer.Flush()
			<-release
			io.WriteString(c.Writer, "done")
			c.Abort()
		})
		if err := a.Listen(os.Getenv("NESTIX_TEST_SIGNAL_ADDR")); err != nil {
			t.Fatal(err)
		}
		return
	}
	if runtime.GOOS == "windows" {
		t.Skip("Unix process signals")
	}
	for _, sig := range []os.Signal{os.Interrupt, syscall.SIGTERM} {
		t.Run(sig.String(), func(t *testing.T) {
			ln, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			addr := ln.Addr().String()
			ln.Close()
			cmd := exec.Command(os.Args[0], "-test.run=^TestApplicationListenSignals$")
			cmd.Env = append(os.Environ(), "NESTIX_TEST_SIGNAL_CHILD=1", "NESTIX_TEST_SIGNAL_ADDR="+addr)
			stdin, err := cmd.StdinPipe()
			if err != nil {
				t.Fatal(err)
			}
			defer stdin.Close()
			stdout, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			observed := make(chan struct{})
			go func() {
				scanner := bufio.NewScanner(stdout)
				for scanner.Scan() {
					if scanner.Text() == "SIGNAL" {
						close(observed)
					}
				}
			}()
			done := make(chan struct{})
			var exitErr error
			go func() { exitErr = cmd.Wait(); close(done) }()
			t.Cleanup(func() {
				cmd.Process.Kill()
				select {
				case <-done:
				case <-time.After(3 * time.Second):
					t.Error("child process did not exit")
				}
			})
			client := http.Client{Timeout: 5 * time.Second}
			defer client.CloseIdleConnections()
			deadline := time.NewTimer(5 * time.Second)
			defer deadline.Stop()
			retry := time.NewTicker(10 * time.Millisecond)
			defer retry.Stop()
			var response *http.Response
			for response == nil {
				response, err = client.Get("http://" + addr)
				if err == nil {
					break
				}
				select {
				case <-done:
					t.Fatalf("startup: %v: %s", exitErr, stderr.String())
				case <-deadline.C:
					t.Fatal("child did not start listening")
				case <-retry.C:
				}
			}
			defer response.Body.Close()
			if err := cmd.Process.Signal(sig); err != nil {
				t.Fatal(err)
			}
			select {
			case <-observed:
			case <-done:
				t.Fatalf("signal terminated process before drain: %v", exitErr)
			case <-time.After(3 * time.Second):
				t.Fatal("signal was not observed")
			}
			if _, err := io.WriteString(stdin, "release\n"); err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(response.Body)
			if err != nil || response.StatusCode != 200 || string(body) != "startdone" {
				t.Fatalf("response truncated on signal: %d %q %v", response.StatusCode, body, err)
			}
			select {
			case <-done:
				if exitErr != nil {
					t.Fatalf("shutdown: %v: %s", exitErr, stderr.String())
				}
			case <-time.After(3 * time.Second):
				t.Fatal("Listen did not return after drain")
			}
		})
	}
}

// Exercise the public option through ListenContext, including actual draining.
func TestApplicationStopTimeout(t *testing.T) {
	lifecycleAssembly(t, []NodeV1{})
	for _, mode := range []string{"deadline", "waiter"} {
		t.Run(mode, func(t *testing.T) {
			release, canceled, exited := make(chan struct{}), make(chan struct{}), make(chan struct{})
			unblock := sync.OnceFunc(func() { close(release) })
			defer unblock()
			app := New(Module{})
			budget := 200 * time.Millisecond
			if mode == "waiter" {
				budget = 1500 * time.Millisecond
			}
			if err := app.SetStopTimeout(budget); err != nil {
				t.Fatal(err)
			}
			app.Use(func(c *gin.Context) {
				if c.Request.URL.Path == "/ready" {
					c.AbortWithStatus(204)
					return
				}
				defer close(exited)
				c.Status(200)
				io.WriteString(c.Writer, "start")
				c.Writer.Flush()
				select {
				case <-release:
					io.WriteString(c.Writer, "done")
				case <-c.Request.Context().Done():
					close(canceled)
					// Keep the response unfinished until forced connection closure
					// is observed; cancellation alone must not complete the body.
					<-release
				}
				c.Abort()
			})
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			addr := listener.Addr().String()
			listener.Close()
			ctx, cancel := context.WithCancel(t.Context())
			done := make(chan struct{})
			var runErr error
			go func() { runErr = app.ListenContext(ctx, addr); close(done) }()
			t.Cleanup(func() {
				cancel()
				wait, finish := context.WithTimeout(context.Background(), 3*time.Second)
				defer finish()
				app.Close(wait)
				select {
				case <-done:
					if runErr != nil && !errors.Is(runErr, context.DeadlineExceeded) {
						t.Error(runErr)
					}
				case <-wait.Done():
					t.Error("ListenContext did not stop")
				}
			})
			client := http.Client{Timeout: 3 * time.Second}
			defer client.CloseIdleConnections()
			retry := time.NewTicker(5 * time.Millisecond)
			defer retry.Stop()
			ready := time.NewTimer(3 * time.Second)
			defer ready.Stop()
			for {
				response, e := client.Get("http://" + addr + "/ready")
				if e == nil {
					response.Body.Close()
					break
				}
				select {
				case <-done:
					t.Fatalf("startup: %v", runErr)
				case <-ready.C:
					t.Fatal("listen timeout")
				case <-retry.C:
				}
			}
			response, err := client.Get("http://" + addr + "/work")
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			wait, finish := context.WithTimeout(t.Context(), 3*time.Second)
			defer finish()
			if mode == "waiter" {
				short, stop := context.WithTimeout(t.Context(), 30*time.Millisecond)
				err := app.Close(short)
				stop()
				if !errors.Is(err, context.DeadlineExceeded) {
					t.Fatal(err)
				}
				select {
				case <-canceled:
					t.Fatal("caller deadline canceled shared drain")
				default:
				}
				unblock()
				if err := app.Close(wait); err != nil {
					t.Fatal(err)
				}
				body, err := io.ReadAll(response.Body)
				if err != nil || string(body) != "startdone" {
					t.Fatal(string(body), err)
				}
			} else {
				if err := app.Close(wait); !errors.Is(err, context.DeadlineExceeded) {
					t.Fatal("configured stop budget not applied", err)
				}
				select {
				case <-canceled:
				case <-wait.Done():
					t.Fatal("forced shutdown did not cancel handler")
				}
				body, err := io.ReadAll(response.Body)
				if err == nil || string(body) != "start" {
					t.Fatal("unexpected forced-close response", string(body), err)
				}
			}
			unblock()
			select {
			case <-exited:
			case <-wait.Done():
				t.Fatal("handler did not exit")
			}
		})
	}
}
