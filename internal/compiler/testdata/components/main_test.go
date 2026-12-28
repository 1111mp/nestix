package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	app "github.com/1111mp/nestix"
	"github.com/1111mp/nestix/route"
	"github.com/gin-gonic/gin"
	"shop.test/store/orders"
)

func TestComponentContext(t *testing.T) {
	a := app.New(Root)
	a.Use(func(c *gin.Context) {
		if _, ok := route.ExecutionFrom(c.Request.Context()); ok {
			panic("unexpected middleware target")
		}
		scenario := c.GetHeader("Scenario")
		timeout := time.Minute
		if scenario == "timeout" {
			timeout = -1
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), timeout)
		defer cancel()
		tr := &orders.Trace{ID: c.GetHeader("X-ID"), Method: c.GetHeader("Method"), Scenario: scenario, Parent: ctx, Cancel: cancel, Errorf: t.Errorf}
		c.Request = c.Request.WithContext(context.WithValue(ctx, orders.TraceKey{}, tr))
		c.Next()
		if got, want := strings.Join(tr.Events, " "), c.GetHeader("X-Want-Trace"); got != want {
			t.Errorf("%s: got [%s], want [%s]", tr.ID, got, want)
		}
	})
	a.UseGlobalInterceptors(func(ctx context.Context, next route.Next) (any, error) {
		orders.Record(ctx, "outer")
		defer orders.Record(ctx, "end")
		return next()
	})
	var addr *net.AddrError
	if err := a.Listen("success"); !errors.As(err, &addr) {
		t.Fatal(err)
	}
	server := httptest.NewServer(app.Probe)
	defer server.Close()
	client := server.Client()
	const guards = "identity policy "
	const enter = guards + "outer in "
	const exit = "out end"
	const full = enter + "handler " + exit
	const fallback = " local global"
	var wg sync.WaitGroup
	for round := range 4 {
		for _, method := range []string{"Admin", "Public"} {
			for _, tc := range []struct {
				name        string
				status      int
				code, trace string
			}{
				{"ok", 200, "", full},
				{"identity-deny", 403, "DENIED", "identity local"},
				{"identity-panic", 500, "PANIC", "identity local global"},
				{"deny", 403, "DENIED", guards + "local"},
				{"guard-panic", 500, "PANIC", guards + "local global"},
				{"short", 200, "", enter + exit},
				{"reject", 403, "DENIED", enter + exit + " local"},
				{"interceptor-panic", 500, "PANIC", enter + exit + fallback},
				{"fail", 409, "FAILED", full + fallback},
				{"panic", 500, "PANIC", full + fallback},
				{"cancel", 408, "CANCELED", full + fallback},
				{"timeout", 408, "TIMEOUT", full + fallback},
			} {
				wg.Go(func() {
					id := fmt.Sprintf("%s-%s-%d", method, tc.name, round)
					req, err := http.NewRequestWithContext(t.Context(), "GET", server.URL+"/orders/"+strings.ToLower(method), nil)
					if err != nil {
						t.Error(err)
						return
					}
					req.Header.Set("Scenario", tc.name)
					req.Header.Set("X-Want-Trace", tc.trace)
					req.Header.Set("Method", method)
					req.Header.Set("X-ID", id)
					resp, err := client.Do(req)
					if err != nil {
						t.Error(err)
						return
					}
					defer resp.Body.Close()
					body, err := io.ReadAll(resp.Body)
					want := fmt.Sprintf("%q", id)
					if tc.status != 200 {
						want = fmt.Sprintf(`{"code":%q}`, tc.code)
					}
					if err != nil || resp.StatusCode != tc.status || string(body) != want {
						t.Errorf("%s: got %d %s (%v), want %d %s", id, resp.StatusCode, body, err, tc.status, want)
					}
				})
			}
		}
	}
	wg.Wait()
}
