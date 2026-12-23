package server_test

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/1111mp/gin-app/prototype/a02/internal/users"
	"github.com/1111mp/gin-app/prototype/a02/route"
	"github.com/1111mp/gin-app/prototype/a02/server"
	"github.com/gin-gonic/gin"
)

func TestNativeConflict(t *testing.T) {
	noop := func(*gin.Context) {}
	for _, path := range []string{"/users/:id", "/users/:name", "/users/:name/detail", "/users/*rest"} {
		app, err := server.Build([]server.Native{
			{"GET", "/ping", "probe.go:1", noop},
			{"GET", path, "legacy.go:8", noop},
		}, users.NewModule())
		if app != nil || err == nil || !strings.Contains(err.Error(), "legacy.go:8") || !strings.Contains(err.Error(), "internal/users/handler.go:") || strings.Contains(err.Error(), "probe.go") {
			t.Fatalf("%s: expected conflict with legacy route, got %v", path, err)
		}
	}
}

func TestStaticAndDifferentMethod(t *testing.T) {
	raw := func(c *gin.Context) { c.String(200, "raw") }
	app, err := server.Build([]server.Native{
		{"GET", "/users/me", "legacy.go:1", raw},
		{"POST", "/users/:name", "legacy.go:2", raw},
	}, users.NewModule())
	if err != nil {
		t.Fatal(err)
	}
	for method, path := range map[string]string{"GET": "/users/me", "POST": "/users/u1"} {
		w := httptest.NewRecorder()
		app.Handler().ServeHTTP(w, httptest.NewRequest(method, path, nil))
		if w.Code != 200 || w.Body.String() != "raw" {
			t.Fatal(w)
		}
	}
}

type spec []route.Route

func (s spec) Spec() []route.Route { return s }

func TestBindingAndResponseBoundary(t *testing.T) {
	type input struct {
		N int `uri:"n" binding:"gt=0"`
	}
	calls := 0
	endpoint := route.Of("GET", "/num/:n", 200, "test.go:3", "Get", func(ctx context.Context, in input) (any, error) {
		calls++
		switch in.N {
		case 1:
			return nil, errors.New("secret")
		case 2:
			panic("secret")
		case 3:
			return make(chan int), nil
		}
		return in.N, nil
	})
	app, err := server.Build(nil, spec{endpoint})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		n      string
		status int
		body   string
		calls  int
	}{
		{"bad", 400, "INVALID_ARGUMENT", 0}, {"0", 400, "INVALID_ARGUMENT", 0},
		{"1", 500, "INTERNAL", 1}, {"2", 500, "INTERNAL", 2}, {"3", 500, "INTERNAL", 3}, {"4", 200, "4", 4},
	} {
		w := httptest.NewRecorder()
		app.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/num/"+tc.n, nil))
		if w.Code != tc.status || !strings.Contains(w.Body.String(), tc.body) || strings.Contains(w.Body.String(), "secret") || calls != tc.calls {
			t.Fatalf("%s: %d %s calls=%d", tc.n, w.Code, w.Body, calls)
		}
	}
}
