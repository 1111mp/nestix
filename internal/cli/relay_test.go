//go:build windows || ginapp_relay

package cli

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/1111mp/gin-app/internal/launch"
)

func TestRelaySwitch(t *testing.T) {
	ctx := t.Context()
	backend := func(name string) launch.RelayReady {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprintf(w, "%s %s %s %s", name, r.Host, r.RequestURI, r.Header.Get("X-Forwarded-For"))
		}))
		t.Cleanup(s.Close)
		return launch.RelayReady{Addr: "127.0.0.1:0", Port: s.Listener.Addr().(*net.TCPAddr).Port}
	}
	old, next := new(child), new(child)
	a, b := backend("a"), backend("b")
	if err := old.publish(ctx, nil, a); err != nil {
		t.Fatal(err)
	}
	defer old.listener.retire(old)
	addr := old.listener.Addr().String()
	client := &http.Client{Transport: &http.Transport{}}
	defer client.CloseIdleConnections()
	check := func(name string) {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, "GET", "http://"+addr+"/api?q=1", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("X-Forwarded-For", "spoofed")
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		body, err := io.ReadAll(res.Body)
		if err != nil || string(body) != name+" "+addr+" /api?q=1 127.0.0.1" {
			t.Fatal(string(body), err)
		}
	}
	check("a")
	conflict := b
	conflict.Addr = addr
	if err := next.publish(ctx, old, conflict); err == nil {
		t.Fatal("bound occupied port")
	}
	check("a")
	if err := next.publish(ctx, old, b); err != nil {
		t.Fatal(err)
	}
	defer next.listener.retire(next)
	old.listener.retire(old)
	check("b")
	next.listener.retire(next)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	ln.Close()
}
