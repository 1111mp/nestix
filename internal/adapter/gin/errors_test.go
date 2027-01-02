package gin

import (
	"bytes"
	"context"
	"errors"
	"log"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/1111mp/nestix/route"
	"github.com/gin-gonic/gin"
)

func TestCommittedResponseSurvivesFailure(t *testing.T) {
	for _, failure := range []string{"error", "panic"} {
		t.Run(failure, func(t *testing.T) {
			engine := gin.New()
			engine.Use(recoverRequest)
			engine.GET("/", func(c *gin.Context) {
				c.String(202, "accepted")
				if failure == "panic" {
					panic("private detail")
				}
				respondError(c, func(error) *route.Error { t.Error("mapped after commit"); return nil }, errors.New("private detail"))
			}, func(*gin.Context) { t.Error("chain continued after failure") })
			w := httptest.NewRecorder()
			engine.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
			if w.Code != 202 || w.Header().Get("Content-Type") != "text/plain; charset=utf-8" || w.Body.String() != "accepted" {
				t.Fatalf("%d %v %q", w.Code, w.Header(), w.Body.String())
			}
		})
	}
}

type failedJSONWriter struct {
	*httptest.ResponseRecorder
	err error
}

func (w failedJSONWriter) Write([]byte) (int, error) { return 0, w.err }

func TestSuccessRenderWriteFailure(t *testing.T) {
	failure := errors.New("write failed")
	engine := gin.New()
	engine.GET("/", func(c *gin.Context) {
		c.Header("Content-Type", "application/vnd.test+json")
		writeSuccess(c, route.Response{Status: 201}, "ok")
		if !c.IsAborted() || len(c.Errors) != 1 || !errors.Is(c.Errors[0], failure) {
			t.Fatalf("write error not propagated: %v", c.Errors)
		}
	}, func(*gin.Context) { t.Error("continued after failed write") })
	w := failedJSONWriter{httptest.NewRecorder(), failure}
	engine.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if w.Code != 201 || w.Header().Get("Content-Length") != "4" || w.Header().Get("Content-Type") != "application/vnd.test+json" {
		t.Fatalf("status %d, headers %v", w.Code, w.Header())
	}
}

type diagnosticTestKey struct{}

func TestContinuationReleasesDiagnosticContext(t *testing.T) {
	for _, fail := range []bool{false, true} {
		var saved context.Context
		r := route.Of("/probe", func(context.Context, struct{}) (string, error) {
			if fail {
				return "", errors.New("failure")
			}
			return "ok", nil
		})
		r.Interceptors = []route.Interceptor{func(ctx context.Context, next route.Next) (any, error) {
			saved = ctx
			return next(context.WithValue(ctx, diagnosticTestKey{}, "child"))
		}}
		r.Filters = []route.ExceptionFilter{route.Catch[error](func(context.Context, error) *route.Error { return &route.Error{Status: 409, Code: "FILTERED"} })}
		h, err := Build("", []route.Route{r})
		if err != nil {
			t.Fatal(err)
		}
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/probe", nil))
		state, ok := saved.Value(executionStateKey{}).(*executionState)
		if !ok || state.ctx != nil {
			t.Fatal("retained context keeps diagnostic child after dispatch")
		}
	}
}

func TestEndpointWriteFailureDoesNotDispatchFilters(t *testing.T) {
	failure := errors.New("connection failed")
	r := route.Of("/probe", func(context.Context, struct{}) (string, error) { return "ok", nil })
	r.Filters = []route.ExceptionFilter{route.Catch[error](func(context.Context, error) *route.Error {
		t.Error("write failure entered encoding Filter")
		return nil
	})}
	checked := false
	h, err := BuildWithMapper("", []route.Route{r}, nil, Middleware{Global: gin.HandlersChain{func(c *gin.Context) {
		c.Next()
		checked = true
		if !c.IsAborted() || len(c.Errors) != 1 || !errors.Is(c.Errors[0], failure) {
			t.Error("write failure not recorded", c.Errors)
		}
	}}})
	if err != nil {
		t.Fatal(err)
	}
	w := failedJSONWriter{httptest.NewRecorder(), failure}
	h.ServeHTTP(w, httptest.NewRequest("GET", "/probe", nil))
	if !checked || w.Code != 200 || w.Body.Len() != 0 {
		t.Fatal(checked, w.Code, w.Body.String())
	}
}

type middlewareTestFilter func(context.Context, error) (*route.Error, bool)

func (f middlewareTestFilter) Catch(ctx context.Context, err error) (*route.Error, bool) {
	return f(ctx, err)
}

type middlewareScopeFilter struct{ calls *int }

func (f middlewareScopeFilter) Catch(context.Context, error) (*route.Error, bool) {
	*f.calls++
	return &route.Error{Status: 501, Code: "SCOPED"}, true
}
func (middlewareScopeFilter) NeedsEndpointScope() bool { return true }

func TestMiddlewareFilterBoundaries(t *testing.T) {
	for _, mode := range []string{"before", "route-before", "after-uncommitted", "after-committed", "endpoint-panic", "filter-panic", "middleware-filter-panic", "decline", "record-error", "unknown", "unknown-panic"} {
		t.Run(mode, func(t *testing.T) {
			globalCalls, localCalls, scopeCalls := 0, 0, 0
			normal := middlewareTestFilter(func(ctx context.Context, err error) (*route.Error, bool) {
				globalCalls++
				if mode != "unknown" && !errors.Is(err, route.PanicError{}) {
					t.Error("raw panic value escaped", err)
				}
				ex, ok := route.ExecutionFrom(ctx)
				if !ok || ex.HasHandler() {
					t.Error("unexpected middleware metadata")
				}
				if mode == "middleware-filter-panic" {
					panic("Filter failed")
				}
				if mode == "decline" {
					return nil, false
				}
				return &route.Error{Status: 500, Code: "GLOBAL"}, true
			})
			r := route.Of("/probe", func(context.Context, struct{}) (string, error) {
				if mode == "endpoint-panic" || mode == "filter-panic" {
					panic("controller")
				}
				return "ok", nil
			})
			r.Filters = []route.ExceptionFilter{middlewareTestFilter(func(context.Context, error) (*route.Error, bool) {
				localCalls++
				if mode == "filter-panic" {
					panic("local filter")
				}
				return &route.Error{Status: 500, Code: "LOCAL"}, true
			})}
			middleware := func(c *gin.Context) {
				if mode == "before" || mode == "middleware-filter-panic" || mode == "decline" || mode == "unknown-panic" {
					panic(&route.Error{Status: 403, Code: "private"})
				}
				if mode == "record-error" {
					c.Error(errors.New("diagnostic only"))
				}
				c.Next()
				if mode == "after-uncommitted" || mode == "after-committed" {
					panic("middleware post")
				}
			}
			routeMiddleware := func(c *gin.Context) {
				if mode == "route-before" {
					panic("route middleware")
				}
				if mode == "after-uncommitted" {
					c.Abort()
					return
				}
				c.Next()
			}
			h, err := BuildWithMapper("", []route.Route{r}, nil, Middleware{
				Filters: []route.ExceptionFilter{normal, middlewareScopeFilter{&scopeCalls}},
				Global:  gin.HandlersChain{middleware}, Routes: map[Endpoint]gin.HandlersChain{{Method: "GET", Path: "/probe"}: {routeMiddleware}},
			})
			if err != nil {
				t.Fatal(err)
			}
			path := "/probe"
			if mode == "unknown" || mode == "unknown-panic" {
				path = "/unknown"
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
			status, body, gc, lc := 500, `{"code":"GLOBAL"}`, 1, 0
			switch mode {
			case "after-committed", "record-error":
				status, body, gc = 200, `"ok"`, 0
			case "endpoint-panic":
				body, gc, lc = `{"code":"LOCAL"}`, 0, 1
			case "filter-panic":
				body, gc, lc = `{"code":"INTERNAL"}`, 0, 1
			case "middleware-filter-panic", "decline":
				body = `{"code":"INTERNAL"}`
			case "unknown":
				status, body, gc = 500, `{"code":"GLOBAL"}`, 1
			}
			if w.Code != status || w.Body.String() != body || globalCalls != gc || localCalls != lc || scopeCalls != 0 {
				t.Fatalf("%d %s global=%d local=%d scoped=%d", w.Code, w.Body, globalCalls, localCalls, scopeCalls)
			}
		})
	}
}

func TestMiddlewarePostResumesAfterEndpointFailure(t *testing.T) {
	post := false
	r := route.Of("/probe", func(context.Context, struct{}) (string, error) { return "", errors.New("controller") })
	r.Filters = []route.ExceptionFilter{route.Catch[error](func(context.Context, error) *route.Error { panic("local Filter failed") })}
	h, err := BuildWithMapper("", []route.Route{r}, nil, Middleware{
		Filters: []route.ExceptionFilter{route.Catch[error](func(context.Context, error) *route.Error { t.Error("global Filter reentered"); return nil })},
		Global:  gin.HandlersChain{func(c *gin.Context) { c.Next(); post = true }},
	})
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/probe", nil))
	want := true
	if post != want || w.Code != 500 || w.Body.String() != `{"code":"INTERNAL"}` {
		t.Fatal(post, w.Code, w.Body.String())
	}
	t.Logf("middleware post executed: %v", post)
}

func TestMiddlewareScopedFilterWarningOnce(t *testing.T) {
	var output bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&output)
	t.Cleanup(func() { log.SetOutput(previous) })
	calls := 0
	h, err := BuildWithMapper("", nil, nil, Middleware{
		Filters: []route.ExceptionFilter{middlewareScopeFilter{&calls}},
		Global:  gin.HandlersChain{func(*gin.Context) { panic("middleware") }},
	})
	if err != nil {
		t.Fatal(err)
	}
	for range 3 {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/unknown", nil))
		if w.Code != 500 || w.Body.String() != `{"code":"INTERNAL"}` {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	if calls != 0 || strings.Count(output.String(), "request-scoped global filter(s)") != 1 {
		t.Fatal(calls, output.String())
	}
}

func TestNotFoundFilters(t *testing.T) {
	for _, mode := range []string{"default", "accept", "decline", "panic", "panic-no-middleware", "invalid", "committed", "abort", "order"} {
		t.Run(mode, func(t *testing.T) {
			calls, scoped, post := 0, 0, false
			mw := Middleware{}
			filter := middlewareTestFilter(func(ctx context.Context, err error) (*route.Error, bool) {
				calls++
				if !errors.Is(err, route.NotFoundError{}) {
					t.Fatalf("unexpected error %v", err)
				}
				ex, ok := route.ExecutionFrom(ctx)
				if !ok || ex.HasHandler() {
					t.Fatal("unexpected handler metadata")
				}
				switch mode {
				case "panic", "panic-no-middleware":
					panic("secret")
				case "decline":
					return nil, false
				case "invalid":
					return nil, true
				}
				return &route.Error{Status: 404, Code: "CUSTOM_NOT_FOUND"}, true
			})
			if mode != "default" {
				mw.Filters = []route.ExceptionFilter{filter, middlewareScopeFilter{&scoped}}
			}
			if mode == "order" {
				mw.Filters = append([]route.ExceptionFilter{middlewareTestFilter(func(context.Context, error) (*route.Error, bool) { t.Fatal("wrong order"); return nil, false })}, mw.Filters...)
			}
			// Exercise recovery without enabling middleware recovery in the other cases.
			if mode == "panic" || mode == "committed" || mode == "abort" {
				mw.Global = gin.HandlersChain{func(c *gin.Context) {
					c.Header("Location", "/old")
					c.Header("X-Request-ID", "trace")
					if mode == "committed" {
						c.String(202, "written")
					}
					if mode == "abort" {
						c.AbortWithStatus(204)
						return
					}
					c.Next()
					post = true
				}}
			}
			h, err := BuildWithMapper("/api", nil, func(error) *route.Error { t.Fatal("business mapper invoked"); return nil }, mw)
			if err != nil {
				t.Fatal(err)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest("GET", "/missing?secret=value", nil))
			status, body, wantCalls := 404, `{"code":"CUSTOM_NOT_FOUND"}`, 1
			switch mode {
			case "default", "decline":
				body = `{"code":"NOT_FOUND"}`
			case "panic", "panic-no-middleware", "invalid":
				status, body = 500, `{"code":"INTERNAL"}`
			case "committed":
				status, body, wantCalls = 202, "written", 0
			case "abort":
				status, body, wantCalls = 204, "", 0
			}
			if mode == "default" {
				wantCalls = 0
			}
			if w.Code != status || w.Body.String() != body || calls != wantCalls || scoped != 0 {
				t.Fatalf("%d %s calls=%d scoped=%d", w.Code, w.Body, calls, scoped)
			}
			if mode == "panic" && (!post || w.Header().Get("X-Request-ID") != "trace" || w.Header().Get("Location") != "") {
				t.Fatal("lost post processing or unsafe headers", w.Header(), post)
			}
		})
	}
}

// Preserve Gin's JSON encoding and Content-Type behavior when replacing the map
// with a fixed response shape, including escaping and malformed UTF-8 handling.
func TestErrorResponseEncodingParity(t *testing.T) {
	for _, code := range []string{"NOT_FOUND", "中文", "<script>&", "quote\"\n\t\\", "\u2028\u2029", string([]byte{0xff, 'x'})} {
		t.Run(code, func(t *testing.T) {
			actual, reference := httptest.NewRecorder(), httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(actual)
			writeError(ctx, &route.Error{Status: 404, Code: code})
			ref, _ := gin.CreateTestContext(reference)
			ref.JSON(404, gin.H{"code": code})
			if actual.Code != reference.Code || actual.Body.String() != reference.Body.String() || actual.Header().Get("Content-Type") != reference.Header().Get("Content-Type") || !ctx.IsAborted() {
				t.Fatalf("actual %d %q %v; reference %d %q %v", actual.Code, actual.Body, actual.Header(), reference.Code, reference.Body, reference.Header())
			}
		})
	}
}
