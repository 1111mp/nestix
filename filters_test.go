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
	"github.com/gin-gonic/gin"
)

type filterFault struct{}

func (*filterFault) Error() string { return "secret" }

func TestExceptionFilterLifecycle(t *testing.T) {
	a := New(Module{})
	calls := 0
	failure := fmt.Errorf("wrapped: %w", &filterFault{})
	answer := func(code string) *route.Error { calls++; return &route.Error{Status: 409, Code: code} }
	a.UseGlobalFilters(route.Catch(func(context.Context, error) *route.Error { return answer("ALL") }))
	a.UseGlobalFilters(
		route.Catch(func(context.Context, *filterFault) *route.Error { return answer("FAULT") }),
		route.Catch(func(_ context.Context, e *route.Error) *route.Error { return answer(e.Code) }),
		route.Catch(func(context.Context, route.PanicError) *route.Error { return answer("RECOVERED") }),
	)
	type input struct {
		Value int `json:"value" binding:"required"`
	}
	fail := func(context.Context, struct{}) (any, error) { return nil, failure }
	deny := route.Of("/guard", fail)
	deny.Guards = []route.Guard{guardFunc(func(context.Context, http.Header) (context.Context, error) {
		return nil, &route.Error{Status: 403, Code: "DENIED"}
	})}
	a.UseInterceptorsFor("GET", "/handled", func(_ context.Context, next route.Next) (any, error) {
		_, err := next()
		if err != failure {
			t.Fatal(err)
		}
		return "handled", nil
	})
	a.UseInterceptorsFor("GET", "/interceptor", func(context.Context, route.Next) (any, error) {
		return nil, errors.New("private")
	})
	h, err := a.handler([]route.Route{deny, route.Of("/handler", fail), route.Of("POST /input", func(context.Context, input) (any, error) { t.Fatal("invalid DTO reached handler"); return nil, nil }),
		route.Of("/handled", fail), route.Of("/interceptor", fail),
		route.Of("/panic", func(context.Context, struct{}) (any, error) { panic(&route.Error{Status: 400, Code: "private"}) }),
		route.Of("/marshal", func(context.Context, struct{}) (any, error) { return brokenOutput{}, nil })})
	if err != nil {
		t.Fatal(err)
	}
	for path, code := range map[string]string{"/guard": "DENIED", "/handler": "FAULT", "/panic": "RECOVERED", "/interceptor": "ALL"} {
		checkResponse(t, h, "GET", path, 409, `{"code":"`+code+`"}`)
	}
	checkResponse(t, h, "POST", "/input", 409, `{"code":"INVALID_ARGUMENT"}`)
	r := httptest.NewRequest("POST", "/input", strings.NewReader("{}"))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 409 || w.Body.String() != `{"code":"INVALID_ARGUMENT"}` {
		t.Fatal(w.Code, w.Body.String())
	}
	checkResponse(t, h, "GET", "/handled", 200, `"handled"`)
	// Characterizes the current response-encoding boundary.
	checkResponse(t, h, "GET", "/marshal", 500, `{"code":"INTERNAL"}`)
	if calls != 6 {
		t.Fatal(calls)
	}
}

func TestFilterFailureIsTerminal(t *testing.T) {
	for _, mode := range []string{"panic", "nil", "bad status", "empty code"} {
		t.Run(mode, func(t *testing.T) {
			calls := 0
			a := New(Module{})
			a.SetErrorMapper(func(error) *route.Error { t.Fatal("unexpected mapper"); return nil })
			a.UseGlobalFilters(route.Catch(func(context.Context, error) *route.Error { t.Fatal("unexpected fallback"); return nil }),
				route.Catch(func(context.Context, error) *route.Error {
					calls++
					switch mode {
					case "panic":
						panic("secret")
					case "bad status":
						return &route.Error{Status: 200, Code: "secret"}
					case "empty code":
						return &route.Error{Status: 401}
					}
					return nil
				}))
			h, err := a.handler([]route.Route{route.Of("/test", func(context.Context, struct{}) (string, error) {
				return "", &route.Error{Status: 401, Code: "original"}
			})})
			if err != nil {
				t.Fatal(err)
			}
			checkResponse(t, h, "GET", "/test", 500, `{"code":"INTERNAL"}`)
			if calls != 1 {
				t.Fatal(calls)
			}
		})
	}
}

func TestFilterBoundaries(t *testing.T) {
	// The before/unknown cases characterize current exception coverage.
	// Committed-response and invalid-filter checks are separate guarantees.
	a := New(Module{})
	a.UseGlobalFilters(route.Catch(func(context.Context, error) *route.Error { t.Fatal("unexpected dispatch"); return nil }))
	a.Use(func(c *gin.Context) {
		switch c.Request.URL.Path {
		case "/before":
			panic("secret")
		case "/written":
			c.String(202, "already written")
		}
	})
	fail := func(context.Context, struct{}) (string, error) { t.Fatal("unexpected handler"); return "", nil }
	routes := []route.Route{route.Of("/before", fail), route.Of("/written", fail)}
	h, err := a.handler(routes)
	if err != nil {
		t.Fatal(err)
	}
	checkResponse(t, h, "GET", "/before", 500, `{"code":"INTERNAL"}`)
	for path, status := range map[string]int{"/unknown": 404, "/written": 202} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != status || status == 202 && w.Body.String() != "already written" {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	for _, f := range []route.ExceptionFilter{nil, route.Catch[error](nil)} {
		bad := New(Module{})
		bad.UseGlobalFilters(f)
		if _, err := bad.handler(routes); err == nil {
			t.Fatal("accepted nil filter")
		}
	}
}

func TestFilterMissPreservesPolicy(t *testing.T) {
	a := New(Module{})
	a.UseGlobalFilters(route.Catch(func(context.Context, *filterFault) *route.Error { t.Fatal("unexpected match"); return nil }))
	calls := 0
	a.SetErrorMapper(func(error) *route.Error { calls++; return nil })
	h, err := a.handler([]route.Route{
		route.Of("/wrapped", func(context.Context, struct{}) (any, error) {
			return nil, fmt.Errorf("secret: %w", &route.Error{Status: 404, Code: "MISSING"})
		}),
		route.Of("/panic", func(context.Context, struct{}) (any, error) { panic("secret") }),
	})
	if err != nil {
		t.Fatal(err)
	}
	checkResponse(t, h, "GET", "/wrapped", 404, `{"code":"MISSING"}`)
	checkResponse(t, h, "GET", "/panic", 500, `{"code":"INTERNAL"}`)
	if calls != 1 {
		t.Fatal(calls)
	}
}
