package main

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	app "github.com/1111mp/nestix"
	"github.com/1111mp/nestix/route"
	"github.com/gin-gonic/gin"
	"shop.test/store/orders"
)

func TestResponses(t *testing.T) {
	a := app.New(Root)
	type writerKey struct{}
	a.UseGlobalInterceptors(func(ctx context.Context, next route.Next) (any, error) {
		out, err := next()
		if w, ok := ctx.Value(writerKey{}).(http.ResponseWriter); ok {
			w.WriteHeader(203)
			_, _ = w.Write([]byte("intercepted"))
		}
		return out, err
	})
	a.Use(func(c *gin.Context) {
		if c.GetHeader("Late") != "" {
			c.Request = c.Request.WithContext(context.WithValue(c.Request.Context(), writerKey{}, c.Writer))
		}
		if c.GetHeader("Early") != "" {
			c.String(203, "once")
		}
		c.Next()
	})
	var addr *net.AddrError
	if err := a.Listen("success"); !errors.As(err, &addr) {
		t.Fatal(err)
	}
	srv := httptest.NewServer(app.Probe)
	defer srv.Close()
	client := srv.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	for _, tc := range []struct {
		name, method, path string
		code               int
		body, result, loc  string
		calls              int32
	}{
		{"legacy", "POST", "old", 200, `"old"`, "", "", 1},
		{"create", "POST", "created", 201, `"created"`, "created", "", 1},
		{"empty", "GET", "empty", 204, "", "empty", "", 1},
		{"reset", "GET", "reset", 205, "", "reset", "", 1},
		{"found", "GET", "go", 302, "<a href=\"/r/new?q=1\">Found</a>.\n\n", "moved", "/r/new?q=1", 1},
		{"keep-method", "POST", "move", 307, "", "", "/r/new", 1},
		{"short", "GET", "short", 202, `"cached"`, "short", "", 0},
		{"filter", "GET", "fail", 422, `{"code":"FAILED"}`, "", "", 1},
		{"panic", "GET", "panic", 500, `{"code":"PANIC"}`, "", "", 1},
		{"encode", "GET", "encode", 500, `{"code":"INTERNAL"}`, "", "", 1},
		{"late", "POST", "created", 203, "intercepted", "", "", 1},
		{"late-error", "GET", "fail", 203, "intercepted", "", "", 1},
		{"written", "POST", "created", 203, "once", "", "", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			orders.Calls.Store(0)
			req, err := http.NewRequest(tc.method, srv.URL+"/r/"+tc.path, strings.NewReader("{}"))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Content-Type", "application/json")
			if strings.HasPrefix(tc.name, "late") {
				req.Header.Set("Late", "yes")
			}
			if tc.name == "written" {
				req.Header.Set("Early", "yes")
			}
			res, err := client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			b, err := io.ReadAll(res.Body)
			if err != nil {
				t.Fatal(err)
			}
			h := res.Header
			if res.StatusCode != tc.code || string(b) != tc.body || h.Get("X-Result") != tc.result || h.Get("Location") != tc.loc || orders.Calls.Load() != tc.calls {
				t.Fatalf("%d %q %v calls=%d", res.StatusCode, b, h, orders.Calls.Load())
			}
			if (tc.code == 204 || tc.code == 205) && h.Get("Content-Type") != "" {
				t.Fatal(h)
			}
			want := ""
			if tc.name == "create" {
				want = "private, no-store"
			}
			if h.Get("Cache-Control") != want {
				t.Fatal(h)
			}
		})
	}
}
