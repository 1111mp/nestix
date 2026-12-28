package main

import (
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	app "github.com/1111mp/nestix"
)

func TestHTTP(t *testing.T) {
	t.Setenv("CONFLICT", "yes")
	if err := app.New(Root).Listen("invalid"); err == nil || !strings.Contains(err.Error(), "duplicate metadata") || app.Probe != nil {
		t.Fatalf("expected conflict before handler construction, got %v", err)
	}
	t.Setenv("CONFLICT", "no")
	application := app.New(Root)
	var address *net.AddrError
	if err := application.Listen("success"); !errors.As(err, &address) {
		t.Fatal(err)
	}
	server := httptest.NewServer(app.Probe)
	defer server.Close()
	staff, auditor := 200, 403
	if os.Getenv("EDITED") == "true" {
		staff, auditor = 403, 200
	}
	allowed := 200
	if os.Getenv("REBOUND") == "true" {
		allowed, staff, auditor = 403, 403, 403
	}
	for _, tc := range []struct {
		path, role string
		status     int
	}{
		{"admin", "admin", allowed}, {"admin", "staff", 403}, {"admin", "", 403},
		{"list", "staff", staff}, {"list", "auditor", auditor}, {"list", "manager", allowed},
		{"list", "admin", 403}, {"list", "", 403}, {"public", "", 200},
		{"catalog/open", "", 200}, {"catalog/edit", "", 403}, {"catalog/edit", "editor", allowed},
	} {
		path := tc.path
		if !strings.Contains(path, "/") {
			path = "orders/" + path
		}
		req, err := http.NewRequest("GET", server.URL+"/"+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("X-Role", tc.role)
		resp, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		want := "\"" + strings.TrimPrefix(tc.path, "catalog/") + "\""
		if tc.status == 403 {
			want = `{"code":"DENIED"}`
		}
		if err != nil || resp.StatusCode != tc.status || string(body) != want {
			t.Errorf("%s %s got %d %s %v, want %d %s", tc.path, tc.role, resp.StatusCode, body, err, tc.status, want)
		}
	}
}
