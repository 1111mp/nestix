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
	// Encoding failures now participate in the endpoint Filter chain.
	checkResponse(t, h, "GET", "/marshal", 409, `{"code":"ALL"}`)
	if calls != 7 {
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
	// Middleware panics use ordinary global Filters; unknown routes stay unchanged.
	// Committed-response and invalid-filter checks are separate guarantees.
	a := New(Module{})
	calls := 0
	a.UseGlobalFilters(route.Catch(func(context.Context, error) *route.Error {
		calls++
		return &route.Error{Status: 500, Code: "MIDDLEWARE"}
	}))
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
	checkResponse(t, h, "GET", "/before", 500, `{"code":"MIDDLEWARE"}`)
	for path, status := range map[string]int{"/unknown": 404, "/written": 202} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != status || status == 202 && w.Body.String() != "already written" {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	if calls != 1 {
		t.Fatal("unexpected global Filter dispatch", calls)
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

type encodingTestOutput func() ([]byte, error)

func (f encodingTestOutput) MarshalJSON() ([]byte, error) { return f() }

type encodingTestFilter func(context.Context, error) (*route.Error, bool)

func (f encodingTestFilter) Catch(ctx context.Context, err error) (*route.Error, bool) {
	return f(ctx, err)
}

func TestResponseEncodingFilterBoundary(t *testing.T) {
	for _, mode := range []string{"error", "panic", "unsupported", "cycle"} {
		for _, policy := range []string{"handle", "decline", "filter-panic", "invalid"} {
			t.Run(mode+"/"+policy, func(t *testing.T) {
				cause := &route.Error{Status: 403, Code: "private encoder detail"}
				var out any
				switch mode {
				case "error":
					out = encodingTestOutput(func() ([]byte, error) { return nil, cause })
				case "panic":
					out = encodingTestOutput(func() ([]byte, error) { panic(cause) })
				case "unsupported":
					out = make(chan int)
				case "cycle":
					cyclic := map[string]any{}
					cyclic["self"] = cyclic
					out = cyclic
				}
				calls := 0
				r := route.Of("/probe", func(context.Context, struct{}) (any, error) { return out, nil })
				r.Response = route.Response{Status: 201, Headers: [][2]string{{"X-Success-Only", "yes"}}}
				r.Filters = []route.ExceptionFilter{
					route.Catch[*route.Error](func(context.Context, *route.Error) *route.Error {
						t.Error("encoder cause matched a business Filter")
						return nil
					}),
					encodingTestFilter(func(ctx context.Context, err error) (*route.Error, bool) {
						calls++
						ex, ok := route.ExecutionFrom(ctx)
						if !ok || ex.Pattern() != "/probe" {
							t.Error("missing encoding execution context")
						}
						encoding, ok := errors.AsType[*route.ResponseEncodingError](err)
						if !ok || encoding.Cause == nil || strings.Contains(err.Error(), "private") {
							t.Error("unsafe or missing encoding classification")
							return nil, true
						}
						if mode == "error" && !errors.Is(encoding.Cause, cause) {
							t.Error("diagnostic cause lost")
						}
						if mode == "panic" && !errors.Is(encoding.Cause, route.PanicError{}) {
							t.Error("panic value exposed")
						}
						if errors.Is(err, cause) {
							t.Error("encoding error unwraps a business error")
						}
						switch policy {
						case "decline":
							return nil, false
						case "filter-panic":
							panic("private Filter detail")
						case "invalid":
							return &route.Error{Status: 200, Code: "invalid"}, true
						}
						return &route.Error{Status: 503, Code: "ENCODING_FAILED"}, true
					}),
				}
				h := contextApp(t, r, func(a *App) {
					a.SetErrorMapper(func(error) *route.Error {
						t.Error("encoding failure reached business mapper")
						return &route.Error{Status: 403, Code: "WRONG"}
					})
					a.Use(func(c *gin.Context) {
						c.Header("Content-Type", "text/csv")
						c.Header("Content-Length", "999")
						c.Header("Content-Disposition", "attachment")
						c.Header("Content-Encoding", "gzip")
						c.Header("Content-Language", "old-language")
						c.Writer.Header()["content-range"] = []string{"bytes 0-1/2"}
						c.Header("Location", "/success")
						c.Header("X-Trace", "kept")
						c.Next()
					})
				})
				w := httptest.NewRecorder()
				h.ServeHTTP(w, httptest.NewRequest("GET", "/probe", nil))
				status, body := 500, `{"code":"INTERNAL"}`
				if policy == "handle" {
					status, body = 503, `{"code":"ENCODING_FAILED"}`
				}
				if w.Code != status || w.Body.String() != body || calls != 1 {
					t.Fatal(w.Code, w.Body.String(), calls)
				}
				if w.Header().Get("Content-Type") != "application/json; charset=utf-8" || w.Header().Get("X-Trace") != "kept" {
					t.Fatal(w.Header())
				}
				for _, key := range []string{"Content-Length", "Content-Disposition", "Content-Encoding", "Content-Language", "Location", "X-Success-Only"} {
					if w.Header().Get(key) != "" {
						t.Error("stale response header", key, w.Header().Get(key))
					}
				}
				for key := range w.Header() {
					if strings.EqualFold(key, "Content-Range") {
						t.Error("content range header survived", key)
					}
				}
			})
		}
	}
}

func TestCommittedEncodingFailureDoesNotDispatch(t *testing.T) {
	var current *gin.Context
	r := route.Of("/probe", func(context.Context, struct{}) (any, error) {
		return encodingTestOutput(func() ([]byte, error) { current.String(202, "already sent"); return nil, errors.New("private") }), nil
	})
	r.Filters = []route.ExceptionFilter{route.Catch[error](func(context.Context, error) *route.Error { t.Error("Filter ran after commit"); return nil })}
	h := contextApp(t, r, func(a *App) { a.Use(func(c *gin.Context) { current = c; c.Next() }) })
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/probe", nil))
	if w.Code != 202 || w.Body.String() != "already sent" || w.Header().Get("Content-Type") != "text/plain; charset=utf-8" {
		t.Fatal(w.Code, w.Header(), w.Body.String())
	}
}

func TestBodylessResponsesSkipEncodingFilters(t *testing.T) {
	for _, response := range []route.Response{{Status: 204}, {Status: 205}, {Status: 302, Redirect: "/next"}} {
		t.Run(fmt.Sprint(response.Status), func(t *testing.T) {
			r := route.Of("/probe", func(context.Context, struct{}) (any, error) {
				return encodingTestOutput(func() ([]byte, error) {
					t.Error("bodyless response was encoded")
					return nil, errors.New("unexpected encoding")
				}), nil
			}).WithResponse(response)
			r.Filters = []route.ExceptionFilter{route.Catch[error](func(context.Context, error) *route.Error { t.Error("unexpected Filter dispatch"); return nil })}
			h := contextApp(t, r, nil)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest("GET", "/probe", nil))
			if w.Code != response.Status {
				t.Fatal(w.Code, w.Body.String())
			}
			if response.Redirect != "" && w.Header().Get("Location") != response.Redirect {
				t.Fatal(w.Header())
			}
		})
	}
}
