package runtime

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	adapter "github.com/1111mp/nestix/internal/adapter/gin"
	"github.com/1111mp/nestix/route"
	"github.com/gin-gonic/gin"
	"go.uber.org/fx"
)

type contractGuard func(context.Context, http.Header) (context.Context, error)

func (f contractGuard) CanActivate(ctx context.Context, h http.Header) (context.Context, error) {
	return f(ctx, h)
}

type contractBody struct {
	io.Reader
	reads int
}

func (b *contractBody) Read(p []byte) (int, error) { b.reads++; return b.Reader.Read(p) }
func (*contractBody) Close() error                 { return nil }

type contractController struct{ user string }
type contractUserKey struct{}

type contractOutput struct{ check func() error }

func (o contractOutput) MarshalJSON() ([]byte, error) {
	if err := o.check(); err != nil {
		return nil, err
	}
	return []byte(`"ok"`), nil
}

type contractWriter struct {
	*httptest.ResponseRecorder
	check func() error
}

func TestResponseEncodingFilterRetainsScope(t *testing.T) {
	constructs := 0
	g := requestGraph{nodes: []Node{{Request: true, New: func() *contractController { constructs++; return &contractController{} }}}}
	ref := scopedRef{0}
	var saved context.Context
	var instance any
	r := route.Of("/probe", func(ctx context.Context, _ struct{}) (any, error) {
		saved = ctx
		var err error
		instance, err = ref.resolve(ctx)
		if err != nil {
			return nil, err
		}
		return contractOutput{check: func() error { return errors.New("encoding failed") }}, nil
	})
	r.BeginScope = g.begin
	r.Filters = []route.ExceptionFilter{route.Catch[*route.ResponseEncodingError](func(ctx context.Context, _ *route.ResponseEncodingError) *route.Error {
		got, err := ref.resolve(ctx)
		if err != nil || got != instance || constructs != 1 {
			t.Error("encoding Filter lost request instance", err, constructs)
		}
		return &route.Error{Status: 500, Code: "ENCODING_FAILED"}
	})}
	h, err := adapter.Build("", []route.Route{r})
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/probe", nil))
	if w.Code != 500 || w.Body.String() != `{"code":"ENCODING_FAILED"}` {
		t.Fatal(w.Code, w.Body.String())
	}
	if _, err := ref.resolve(saved); err == nil {
		t.Fatal("scope survived encoding failure dispatch")
	}
}

func (w contractWriter) Write(p []byte) (int, error) {
	if err := w.check(); err != nil {
		return 0, err
	}
	return w.ResponseRecorder.Write(p)
}

// Preserve lazy construction and the endpoint scope boundary while the
// lifecycle and interceptor APIs evolve. See docs/design/request-contract.md.
func TestRequestContractLazyConstructionAndRelease(t *testing.T) {
	for _, timeout := range []time.Duration{0, time.Second} {
		t.Run(timeout.String(), func(t *testing.T) { testRequestContractLazyConstructionAndRelease(t, timeout) })
	}
}

func testRequestContractLazyConstructionAndRelease(t *testing.T, timeout time.Duration) {
	for _, tc := range []struct {
		name, body, response                string
		status, inputs, constructs, filters int
	}{
		{"guard-denied", "{", `{"code":"DENIED"}`, 403, 0, 0, 0},
		{"interceptor-cache", "{", `"cached"`, 200, 0, 0, 0},
		{"binding-error", "{", `{"code":"INVALID_ARGUMENT"}`, 400, 1, 0, 0},
		{"validation-error", "{}", `{"code":"INVALID_ARGUMENT"}`, 400, 1, 0, 0},
		{"success", `{"name":"Ada"}`, `"ok"`, 200, 1, 1, 0},
		{"controller-error", `{"name":"Ada"}`, `{"code":"FILTERED"}`, 409, 1, 1, 1},
		{"controller-panic", `{"name":"Ada"}`, `{"code":"FILTERED"}`, 409, 1, 1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inputs, constructs, invoked, filtered, encoded := 0, 0, 0, 0, 0
			failure := errors.New("controller failure")
			var factoryContext context.Context
			var resolve func(context.Context) (any, error)
			var instance *contractController
			n := Node{Request: true, New: func(ctx context.Context) *contractController {
				constructs++
				factoryContext = ctx
				instance = &contractController{user: ctx.Value(contractUserKey{}).(string)}
				return instance
			}}
			n.Routes = func(v any) []route.Route {
				resolve = v.(func(context.Context) (any, error))
				type input struct {
					Name string `json:"name" binding:"required"`
				}
				r := route.Of("POST /probe", func(ctx context.Context, in input) (any, error) {
					value, err := resolve(ctx)
					if err != nil {
						return nil, err
					}
					invoked++
					ex, ok := route.ExecutionFrom(ctx)
					if !ok || ex.Pattern() != "/probe" || value != instance || instance.user != "viewer" || in.Name != "Ada" {
						t.Error("controller lost execution metadata, guard value or bound input")
					}
					switch tc.name {
					case "controller-error":
						return nil, failure
					case "controller-panic":
						panic(failure)
					}
					return contractOutput{check: func() error {
						encoded++
						current, err := resolve(ctx)
						if err != nil || current != instance {
							return errors.New("scope ended before response encoding")
						}
						return nil
					}}, nil
				})
				r.NewInput = func() any { inputs++; return new(input) }
				r.Guards = []route.Guard{contractGuard(func(ctx context.Context, _ http.Header) (context.Context, error) {
					if constructs != 0 {
						t.Error("controller constructed before guard")
					}
					if tc.name == "guard-denied" {
						return ctx, &route.Error{Status: 403, Code: "DENIED"}
					}
					return context.WithValue(ctx, contractUserKey{}, "viewer"), nil
				})}
				r.Interceptors = []route.Interceptor{func(ctx context.Context, next route.Next) (any, error) {
					if constructs != 0 || inputs != 0 {
						t.Error("constructed or bound before interceptor")
					}
					if tc.name == "interceptor-cache" {
						return "cached", nil
					}
					return next()
				}}
				if tc.filters > 0 {
					r.Filters = []route.ExceptionFilter{route.Catch[error](func(ctx context.Context, cause error) *route.Error {
						filtered++
						value, err := resolve(ctx)
						if err != nil || value != instance || constructs != 1 {
							t.Error("filter lost the original scoped controller", err)
						}
						if tc.name == "controller-error" && !errors.Is(cause, failure) {
							t.Error("lost error identity", cause)
						}
						if tc.name == "controller-panic" && !errors.Is(cause, route.PanicError{}) {
							t.Error("panic was not classified", cause)
						}
						return &route.Error{Status: 409, Code: "FILTERED"}
					})}
				}
				return []route.Route{r}
			}
			var routes []route.Route
			opt, err := Assembly([]Node{n}, &routes, nil, nil, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			if err := fx.New(fx.NopLogger, opt).Err(); err != nil {
				t.Fatal(err)
			}
			if constructs != 0 {
				t.Fatal("request factory ran during assembly")
			}
			postMiddleware := false
			h, err := adapter.BuildWithMapper("", routes, nil, adapter.Middleware{RequestTimeout: timeout, Global: gin.HandlersChain{func(c *gin.Context) {
				c.Next()
				postMiddleware = true
				if factoryContext != nil {
					if _, err := resolve(factoryContext); err == nil {
						t.Error("endpoint scope survived into middleware post-processing")
					}
				}
			}}})
			if err != nil {
				t.Fatal(err)
			}
			body := &contractBody{Reader: strings.NewReader(tc.body)}
			req := httptest.NewRequest("POST", "/probe", body)
			req.Header.Set("Content-Type", "application/json")
			writeChecked := false
			w := contractWriter{ResponseRecorder: httptest.NewRecorder(), check: func() error {
				if factoryContext == nil {
					return nil
				}
				writeChecked = true
				value, err := resolve(factoryContext)
				if err != nil || value != instance {
					return errors.New("scope ended before response write")
				}
				return nil
			}}
			h.ServeHTTP(w, req)
			if w.Code != tc.status || w.Body.String() != tc.response {
				t.Fatalf("response %d %s", w.Code, w.Body)
			}
			if inputs != tc.inputs || constructs != tc.constructs || invoked != tc.constructs || filtered != tc.filters {
				t.Fatalf("inputs=%d constructs=%d invoked=%d filters=%d", inputs, constructs, invoked, filtered)
			}
			if !postMiddleware || tc.inputs == 0 && body.reads != 0 {
				t.Fatalf("middleware post=%v body reads=%d", postMiddleware, body.reads)
			}
			if (tc.name == "success") != (encoded == 1) {
				t.Fatalf("encoding calls=%d", encoded)
			}
			if tc.constructs > 0 && !writeChecked {
				t.Error("response write was not checked")
			}
			if req.Context().Value(contractUserKey{}) != nil {
				t.Error("guard value mutated the original request context")
			}
		})
	}
}

func TestRequestContractConcurrentScopeIsolation(t *testing.T) {
	var sequence atomic.Uint64
	g := requestGraph{nodes: []Node{{Request: true, New: func(ctx context.Context) *contractController {
		return &contractController{user: ctx.Value(contractUserKey{}).(string)}
	}}}}
	var wg sync.WaitGroup
	for range 128 {
		wg.Go(func() {
			id := strconv.FormatUint(sequence.Add(1), 10)
			ctx, release := g.begin(context.WithValue(t.Context(), contractUserKey{}, id))
			defer release()
			ref := scopedRef{0}
			first, err := ref.resolve(ctx)
			if err != nil {
				t.Error(err)
				return
			}
			second, err := ref.resolve(ctx)
			if err != nil || first != second || first.(*contractController).user != id {
				t.Errorf("scope %s lost identity: %v", id, err)
			}
		})
	}
	wg.Wait()
}

type middlewareRequestFilter struct{}

func (*middlewareRequestFilter) Catch(context.Context, error) (*route.Error, bool) {
	return &route.Error{Status: 501, Code: "SCOPED"}, true
}

func TestMiddlewareFilterDoesNotConstructScope(t *testing.T) {
	constructs, normalCalls := 0, 0
	var routes []route.Route
	filters := []route.ExceptionFilter{route.Catch[error](func(context.Context, error) *route.Error {
		normalCalls++
		return &route.Error{Status: 500, Code: "GLOBAL"}
	})}
	options, err := Assembly([]Node{
		{Request: true, GlobalFilter: true, New: func() *middlewareRequestFilter { constructs++; return &middlewareRequestFilter{} }},
		{New: func() *struct{} { return &struct{}{} }, Routes: func(any) []route.Route {
			return []route.Route{route.Of("/probe", func(context.Context, struct{}) (string, error) { return "ok", nil })}
		}},
	}, &routes, nil, nil, &filters, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := fx.New(fx.NopLogger, options).Err(); err != nil {
		t.Fatal(err)
	}
	// Put the scoped wrapper last so failing to partition it would swallow fallback.
	filters[0], filters[1] = filters[1], filters[0]
	h, err := adapter.BuildWithMapper("", routes, nil, adapter.Middleware{Filters: filters, Global: gin.HandlersChain{func(*gin.Context) { panic("middleware") }}})
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/probe", nil))
	if constructs != 0 || normalCalls != 1 || w.Code != 500 || w.Body.String() != `{"code":"GLOBAL"}` {
		t.Fatal(constructs, normalCalls, w.Code, w.Body.String())
	}
	// Unknown routes must not construct the actual request-scoped filter either.
	h, err = adapter.BuildWithMapper("", routes, nil, adapter.Middleware{Filters: filters})
	if err != nil {
		t.Fatal(err)
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/missing", nil))
	if constructs != 0 || normalCalls != 2 || w.Code != 500 {
		t.Fatal(constructs, normalCalls, w.Code)
	}

}
