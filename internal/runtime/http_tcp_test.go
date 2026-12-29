//go:build t50

package runtime

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"sync/atomic"
	"testing"
	"time"
)

// Keep slow network probes separate from the regular shutdown regressions.
const pauseTCP = 6 * time.Second

func TestTCPTimeouts(t *testing.T) {
	t.Run("header", func(t *testing.T) {
		t.Parallel()
		var hits atomic.Int32
		p := startTCP(t, func(http.ResponseWriter, *http.Request) { hits.Add(1) })
		c, r := p.dial(t)
		start := time.Now()
		sendTCP(t, c, "GET / HTTP/1.1\r\nHost: loc")
		_, err := r.ReadByte()
		d := time.Since(start)
		t.Logf("partial header: %v after %v, handler calls=%d", err, d, hits.Load())
		if !errors.Is(err, io.EOF) || d < 4500*time.Millisecond || d > 8*time.Second || hits.Load() != 0 {
			t.Fatal("unexpected header timeout")
		}
	})
	for _, size := range []int{2, 1 << 20} {
		t.Run(fmt.Sprintf("body-%d", size), func(t *testing.T) {
			t.Parallel()
			p := startTCP(t, func(w http.ResponseWriter, r *http.Request) {
				n, err := io.Copy(io.Discard, r.Body)
				if err != nil {
					http.Error(w, err.Error(), 400)
					return
				}
				fmt.Fprint(w, n)
			})
			c, r := p.dial(t)
			start := time.Now()
			sendTCP(t, c, fmt.Sprintf("POST / HTTP/1.1\r\nHost: local\r\nContent-Length: %d\r\nExpect: 100-continue\r\n\r\n", size))
			expectTCP(t, r, 100, "")
			parts := 2
			if size > 2 {
				parts = 4
			}
			chunk := string(bytes.Repeat([]byte("a"), size/parts))
			for i := 0; i < parts; i++ {
				if i > 0 {
					time.Sleep(pauseTCP / time.Duration(parts-1))
				}
				sendTCP(t, c, chunk)
			}
			expectTCP(t, r, 200, fmt.Sprint(size))
			t.Logf("100 -> 200, %d bytes in %d parts, %v", size, parts, time.Since(start))
		})
	}
	t.Run("idle", func(t *testing.T) {
		t.Parallel()
		p := startTCP(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })
		c, r := p.dial(t)
		sendTCP(t, c, getTCP)
		expectTCP(t, r, 204, "")
		start := time.Now()
		time.Sleep(pauseTCP)
		sendTCP(t, c, getTCP)
		expectTCP(t, r, 204, "")
		t.Logf("204 -> 204 on same connection after %v", time.Since(start))
	})
	t.Run("slow-reader", func(t *testing.T) {
		t.Parallel()
		const size = 16 << 20
		finished := make(chan error, 1)
		p := startTCP(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Length", fmt.Sprint(size))
			w.(http.Flusher).Flush()
			_, err := io.Copy(w, bytes.NewReader(make([]byte, size)))
			finished <- err
		})
		c, r := p.dial(t)
		checkTCP(t, c.(*net.TCPConn).SetReadBuffer(64<<10))
		sendTCP(t, c, getTCP)
		body := responseTCP(t, r, 200)
		defer body.Close()
		start := time.Now()
		select {
		case err := <-finished:
			t.Fatalf("no sustained backpressure: %v", err)
		case <-time.After(pauseTCP):
		}
		n, err := io.Copy(io.Discard, body)
		checkTCP(t, err)
		if n != size {
			t.Fatalf("received %d bytes", n)
		}
		select {
		case err := <-finished:
			checkTCP(t, err)
		case <-time.After(time.Second):
			t.Fatal("write still pending")
		}
		t.Logf("200, write pending at 6s, received %d bytes in %v", n, time.Since(start))
	})
	t.Run("stream", func(t *testing.T) {
		t.Parallel()
		p := startTCP(t, func(w http.ResponseWriter, r *http.Request) {
			for i := 0; i < 4; i++ {
				if i > 0 {
					select {
					case <-r.Context().Done():
						return
					case <-time.After(pauseTCP / 3):
					}
				}
				fmt.Fprintln(w, i)
				w.(http.Flusher).Flush()
			}
		})
		c, r := p.dial(t)
		start := time.Now()
		sendTCP(t, c, getTCP)
		body := responseTCP(t, r, 200)
		defer body.Close()
		lines := bufio.NewReader(body)
		for i := 0; i < 4; i++ {
			line, err := lines.ReadString('\n')
			checkTCP(t, err)
			if line != fmt.Sprintln(i) {
				t.Fatalf("chunk %q", line)
			}
			t.Logf("200, chunk %d at %v", i, time.Since(start))
		}
		if _, err := lines.ReadByte(); err != io.EOF {
			t.Fatalf("end of stream: %v", err)
		}
	})
}
