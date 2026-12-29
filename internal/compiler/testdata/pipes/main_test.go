package main

import (
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	app "github.com/1111mp/nestix"
	"github.com/gin-gonic/gin/binding"
	"shop.test/store/orders"
)

type counter struct {
	binding.StructValidator
	n atomic.Int32
}

func (c *counter) ValidateStruct(v any) error { c.n.Add(1); return c.StructValidator.ValidateStruct(v) }
func TestPipes(t *testing.T) {
	c := &counter{StructValidator: binding.Validator}
	binding.Validator = c
	defer func() { binding.Validator = c.StructValidator }()
	var addr *net.AddrError
	if err := app.New(Root).Listen("success"); !errors.As(err, &addr) {
		t.Fatal(err)
	}
	server := httptest.NewServer(app.Probe)
	defer server.Close()
	const valid = `{"name":" Ada "}`
	const path = "/orders/007?count=2"
	const start = "guard enter "
	const parse = start + "global parse "
	const trim = parse + "trim "
	const all = trim + "upper "
	const fail = "error filter"
	for _, tc := range []struct {
		scenario, path, body string
		status               int
		response, trace      string
		validated            int32
	}{
		{"ok", path, valid, 200, `"7/2/ADA"`, all + "controller exit", 1},
		{"deny", path, "{", 403, `{"code":"DENIED"}`, "guard filter", 0},
		{"short", path, "{", 200, `"cache"`, start + "short", 0},
		{"json", path, "{", 400, `{"code":"INVALID_ARGUMENT"}`, start + fail, 0},
		{"query", "/orders/7?count=x", valid, 400, `{"code":"INVALID_ARGUMENT"}`, start + fail, 0},
		{"bad", "/orders/x?count=1", valid, 400, `{"code":"BAD_ID"}`, parse + fail, 0},
		{"limit", "/orders/101?count=1", valid, 400, `{"code":"BAD_ID"}`, parse + fail, 0},
		{"reject", path, valid, 422, `{"code":"REJECTED"}`, trim + fail, 0},
		{"private", path, valid, 500, `{"code":"INTERNAL"}`, trim + fail, 0},
		{"panic", path, valid, 500, `{"code":"RECOVERED"}`, trim + "filter", 0},
		{"empty", path, `{"name":"  "}`, 400, `{"code":"INVALID_ARGUMENT"}`, all + fail, 1},
		{"zero", "/orders/0?count=1", valid, 400, `{"code":"INVALID_ARGUMENT"}`, all + fail, 1},
		{"other", "/orders/7", "", 200, "7", parse + "other exit", 1},
		{"uri-type", "/orders/x", "", 400, `{"code":"INVALID_ARGUMENT"}`, start + fail, 0},
		{"uri", "/orders/0", "", 400, `{"code":"INVALID_ARGUMENT"}`, parse + fail, 1},
	} {
		t.Run(tc.scenario, func(t *testing.T) {
			method := "POST"
			if tc.body == "" {
				method = "GET"
			}
			req, err := http.NewRequest(method, server.URL+tc.path, strings.NewReader(tc.body))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Scenario", tc.scenario)
			req.Header.Set("Content-Type", "application/json")
			res, err := server.Client().Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			data, err := io.ReadAll(res.Body)
			if err != nil {
				t.Fatal(err)
			}
			got := orders.Drain()
			n := c.n.Swap(0)
			if res.StatusCode != tc.status || string(data) != tc.response || got != tc.trace || n != tc.validated {
				t.Fatalf("got %d %s [%s] validations=%d, want %d %s [%s] validations=%d", res.StatusCode, data, got, n, tc.status, tc.response, tc.trace, tc.validated)
			}
		})
	}
}
