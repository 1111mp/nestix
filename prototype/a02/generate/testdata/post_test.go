package integration_test

import (
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/1111mp/gin-app/prototype/a02/internal/users"
	"github.com/1111mp/gin-app/prototype/a02/server"
)

func post(t *testing.T, path string, status int, want string) {
	t.Helper()
	app, err := server.Build(nil, users.NewModule())
	if err != nil {
		t.Fatal(err)
	}
	s := httptest.NewServer(app.Handler())
	defer s.Close()
	resp, err := s.Client().Post(s.URL+path, "application/json", strings.NewReader(`{"name":"Ada"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != status || string(b) != want || resp.Header.Get("X-Request-ID") == "" {
		t.Fatalf("%s: %v %d %s", path, err, resp.StatusCode, b)
	}
}
func TestCreate(t *testing.T) { post(t, "/users", 201, `"Ada"`) }
func TestUpdate(t *testing.T) { post(t, "/users/u1", 200, `"u1:Ada"`) }
