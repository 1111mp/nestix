package nestix

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/1111mp/nestix/route"
)

func checkResponse(t *testing.T, h http.Handler, method, path string, status int, body string) {
	t.Helper()
	w := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, nil)
	if method == http.MethodPost {
		req = httptest.NewRequest(method, path, strings.NewReader("{"))
	}
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(w, req)
	if w.Code != status || w.Header().Get("Content-Type") != "application/json; charset=utf-8" || w.Body.String() != body {
		t.Fatalf("%s %s: %d %v %q", method, path, w.Code, w.Header(), w.Body.String())
	}
}

func TestAppErrorMapperIsolation(t *testing.T) {
	secret := errors.New("private detail")
	routes := []route.Route{route.Of("/err", func(context.Context, struct{}) (string, error) { return "", fmt.Errorf("wrapped: %w", secret) })}
	for _, tc := range []struct {
		status int
		code   string
	}{
		{404, "MISSING"}, {409, "CONFLICT"}, {500, "INTERNAL"},
	} {
		t.Run(tc.code, func(t *testing.T) {
			t.Parallel()
			app := New(Module{})
			if tc.status != 500 {
				app.SetErrorMapper(func(err error) *route.Error {
					if !errors.Is(err, secret) {
						return nil
					}
					return &route.Error{Status: tc.status, Code: tc.code}
				})
			}
			h, err := app.handler(routes)
			if err != nil {
				t.Fatal(err)
			}
			for range 32 {
				checkResponse(t, h, "GET", "/err", tc.status, `{"code":"`+tc.code+`"}`)
			}
		})
	}
}

type domainError struct{}

func (domainError) Error() string { return "private detail" }
func (domainError) As(target any) bool {
	dst, ok := target.(**route.Error)
	if ok {
		*dst = &route.Error{Status: 409, Code: "CONFLICT"}
	}
	return ok
}

type brokenOutput struct{}

func (brokenOutput) MarshalJSON() ([]byte, error) {
	return nil, &route.Error{Status: 403, Code: "private marshal detail"}
}

func TestAppErrorMapper(t *testing.T) {
	calls := 0
	app := New(Module{})
	app.SetErrorMapper(func(err error) *route.Error {
		calls++
		switch err.Error() {
		case "panic":
			panic("private mapper failure")
		case "low":
			return &route.Error{Status: 399, Code: "private"}
		case "high":
			return &route.Error{Status: 600, Code: "private"}
		case "empty":
			return &route.Error{Status: 403}
		case "INVALID_ARGUMENT":
			return &route.Error{Status: 422, Code: "BAD_INPUT"}
		}
		return nil
	})
	type input struct {
		ID string `uri:"id"`
	}
	invoke := func(_ context.Context, in input) (any, error) {
		switch in.ID {
		case "domain":
			return nil, domainError{}
		case "wrapped":
			return nil, fmt.Errorf("secret: %w", &route.Error{Status: 404, Code: "MISSING"})
		case "crash":
			panic(&route.Error{Status: 401, Code: "private"})
		case "marshal":
			return brokenOutput{}, nil
		}
		return nil, errors.New(in.ID)
	}
	h, err := app.handler([]route.Route{route.Of("/:id", invoke), route.Of("POST /:id", func(context.Context, struct {
		Name string `json:"name"`
	}) (any, error) {
		t.Fatal("missing JSON reached controller")
		return nil, nil
	})})
	if err != nil {
		t.Fatal(err)
	}
	checkResponse(t, h, "POST", "/input", 422, `{"code":"BAD_INPUT"}`)
	checkResponse(t, h, "GET", "/wrapped", 404, `{"code":"MISSING"}`)
	checkResponse(t, h, "GET", "/domain", 409, `{"code":"CONFLICT"}`)
	for _, p := range []string{"panic", "low", "high", "empty", "unknown", "crash", "marshal"} {
		calls = 0
		checkResponse(t, h, "GET", "/"+p, 500, `{"code":"INTERNAL"}`)
		want := 1
		if p == "crash" || p == "marshal" {
			want = 0
		}
		if calls != want {
			t.Errorf("%s: mapper called %d times, want %d", p, calls, want)
		}
	}
}
