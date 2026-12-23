package integration_test

import (
	"encoding/json"
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/1111mp/gin-app/prototype/a02/internal/catalog"
	"github.com/1111mp/gin-app/prototype/a02/internal/users"
	"github.com/1111mp/gin-app/prototype/a02/server"
)

func TestHTTP(t *testing.T) {
	const prefix = "PREFIX"
	app, err := server.Build(nil, users.NewModule(), catalog.NewModule())
	if prefix == "conflict" {
		if app != nil || err == nil || !strings.Contains(err.Error(), "internal/users/handler.go:") || !strings.Contains(err.Error(), "internal/catalog/handler.go:") || !strings.Contains(err.Error(), "conflicts") {
			t.Fatalf("expected both sources before listen, got %v", err)
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(app.Handler())
	defer srv.Close()
	check := func(path string, status int, want string) {
		t.Helper()
		resp, err := srv.Client().Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode != status || resp.Header.Get("X-Request-ID") == "" {
			t.Fatalf("%s: %v %d %s", path, err, resp.StatusCode, body)
		}
		if want == "USER_NOT_FOUND" {
			var got map[string]string
			if json.Unmarshal(body, &got) != nil || got["code"] != want || got["request_id"] != resp.Header.Get("X-Request-ID") {
				t.Fatalf("%s: %s", path, body)
			}
		} else if want != "" && string(body) != want {
			t.Fatalf("%s: %s", path, body)
		}
	}
	check("/catalog", 200, `["book"]`)
	for _, p := range []string{"/users", "/people"} {
		if p != prefix {
			check(p+"/u1", 404, "")
			continue
		}
		check(p+"/u1", 200, `{"id":"u1"}`)
		check(p+"/u1?id=missing", 200, `{"id":"u1"}`)
		check(p+"/missing", 404, "USER_NOT_FOUND")
	}
}
