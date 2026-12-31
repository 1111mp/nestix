package gin_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/1111mp/nestix/internal/adapter/gin"
	"github.com/1111mp/nestix/route"
)

type input struct {
	ID string `uri:"id" binding:"required"`
}

func get(ctx context.Context, in input) (any, error) {
	switch in.ID {
	case "anonymous":
		return nil, &route.Error{Status: 401, Code: "UNAUTHORIZED"}
	case "denied":
		return nil, &route.Error{Status: 403, Code: "FORBIDDEN"}
	case "missing":
		return nil, fmt.Errorf("private detail: %w", &route.Error{Status: 404, Code: "USER_NOT_FOUND"})
	case "error":
		return nil, errors.New("private detail")
	case "invalid":
		return nil, &route.Error{Status: 200, Code: "private detail"}
	case "panic":
		panic("private detail")
	case "typed-nil":
		return nil, (*route.Error)(nil)
	case "badjson":
		return make(chan int), nil
	}
	return map[string]string{"id": in.ID}, ctx.Err()
}

func TestGET(t *testing.T) {
	h, err := gin.Build("/api/", []route.Route{
		route.Of("/users/:id", get),
		route.Of("/users/search", func(context.Context, struct{}) (string, error) { return "static", nil }),
		route.Of("/no-id", get),
	})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	defer srv.Close()
	for _, tc := range []struct {
		path   string
		status int
		body   string
	}{
		{"/api/users/search", 200, `"static"`},
		{"/api/users/u1", 200, `{"id":"u1"}`},
		{"/api/users/anonymous", 401, `{"code":"UNAUTHORIZED"}`},
		{"/api/users/denied", 403, `{"code":"FORBIDDEN"}`},
		{"/api/users/typed-nil", 500, `{"code":"INTERNAL"}`},
		{"/api/users/missing", 404, `{"code":"USER_NOT_FOUND"}`},
		{"/users/u1", 404, "404 page not found"},
		{"/api/no-id", 400, `{"code":"INVALID_ARGUMENT"}`},
		{"/api/users/error", 500, `{"code":"INTERNAL"}`},
		{"/api/users/invalid", 500, `{"code":"INTERNAL"}`},
		{"/api/users/panic", 500, `{"code":"INTERNAL"}`},
		{"/api/users/badjson", 500, `{"code":"INTERNAL"}`},
	} {
		t.Run(tc.path, func(t *testing.T) {
			resp, err := srv.Client().Get(srv.URL + tc.path)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			body, err := io.ReadAll(resp.Body)
			contentType := "application/json; charset=utf-8"
			if tc.path == "/users/u1" {
				contentType = "text/plain"
			}
			if got := resp.Header.Get("Content-Type"); got != contentType {
				t.Errorf("Content-Type = %q, want %q", got, contentType)
			}
			if err != nil || resp.StatusCode != tc.status || string(body) != tc.body {
				t.Fatalf("HTTP %d %s %v", resp.StatusCode, body, err)
			}
			t.Logf("HTTP %d %s", resp.StatusCode, body)
		})
	}
}

func TestInvalidRegistration(t *testing.T) {
	r := route.Of("/users/:id", get)
	for _, tc := range []struct {
		prefix string
		routes []route.Route
	}{
		{"api", nil},
		{"", []route.Route{{Path: "/users"}}},
		{"/api", []route.Route{r, r}},
	} {
		if h, err := gin.Build(tc.prefix, tc.routes); err == nil || h != nil {
			t.Fatalf("expected registration error, got %v, %v", h, err)
		}
	}
}

func TestRequestCancellation(t *testing.T) {
	h, err := gin.Build("", []route.Route{route.Of("/users/:id", get)})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequestWithContext(ctx, http.MethodGet, "/users/u1", nil))
	if w.Code != 500 {
		t.Fatalf("request context not forwarded: %d", w.Code)
	}
}

func TestURIValidationBeforeInvoke(t *testing.T) {
	type number struct {
		N int `uri:"n" binding:"gt=0"`
	}
	calls := 0
	r := route.Of("/num/:n", func(_ context.Context, in number) (int, error) {
		calls++
		return in.N, nil
	})
	h, err := gin.Build("", []route.Route{r})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		value         string
		status, calls int
		body          string
	}{
		{"bad", 400, 0, `{"code":"INVALID_ARGUMENT"}`},
		{"0", 400, 0, `{"code":"INVALID_ARGUMENT"}`},
		{"4", 200, 1, "4"},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/num/"+tc.value, nil))
		if w.Code != tc.status || calls != tc.calls || w.Body.String() != tc.body {
			t.Fatalf("%s: HTTP %d %s, %d calls", tc.value, w.Code, w.Body, calls)
		}
	}
}

func TestWriteRoutes(t *testing.T) {
	type item struct {
		ID   string `uri:"id" json:"id" binding:"required"`
		Name string `json:"name" binding:"required"`
	}
	save := func(_ context.Context, v item) (item, error) { return v, nil }
	h, err := gin.Build("", []route.Route{
		route.Of("POST /items/:id", save),
		route.Of("PUT /items/:id", save),
		route.Of("DELETE /items/:id", get),
		route.Of("/items/:id", get),
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		method, content, body string
		status                int
		want                  string
	}{
		{"POST", "application/json", `{"name":"hat"}`, 200, `{"id":"one","name":"hat"}`},
		{"PUT", "application/json; charset=utf-8", `{"name":"hat","id":"two"}`, 200, `{"id":"one","name":"hat"}`},
		{"PUT", "application/json", `{}`, 400, `{"code":"INVALID_ARGUMENT"}`},
		{"POST", "application/json", "{}{}", 400, `{"code":"INVALID_ARGUMENT"}`},
		{"POST", "application/json", "null", 400, `{"code":"INVALID_ARGUMENT"}`},
		{"POST", "text/plain", `{"name":"hat"}`, 400, `{"code":"INVALID_ARGUMENT"}`},
		{"POST", "application/json", "[]", 400, `{"code":"INVALID_ARGUMENT"}`},
		{"POST", "application/json; charset=latin1", "{}", 415, `{"code":"UNSUPPORTED_MEDIA_TYPE"}`},
		{"POST", "application/json", strings.Repeat(" ", 1<<20+1), 413, `{"code":"BODY_TOO_LARGE"}`},
		{"DELETE", "", "", 200, `{"id":"one"}`},
		{"GET", "", "", 200, `{"id":"one"}`},
	} {
		req := httptest.NewRequest(tc.method, "/items/one", strings.NewReader(tc.body))
		req.Header.Set("Content-Type", tc.content)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if got := w.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
			t.Errorf("%s %d: Content-Type = %q", tc.method, tc.status, got)
		}
		if w.Code != tc.status || w.Body.String() != tc.want {
			t.Errorf("%s: %d %s", tc.method, w.Code, w.Body)
		}
	}
}
