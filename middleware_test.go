package nestix

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/1111mp/nestix/route"
	"github.com/gin-gonic/gin"
)

func TestMiddlewareOrder(t *testing.T) {
	var events []string
	mark := func(name string) gin.HandlerFunc {
		return func(c *gin.Context) {
			events = append(events, name)
			c.Next()
			if !c.Writer.Written() {
				t.Error("response missing on exit")
			}
			events = append(events, "-"+name)
		}
	}
	a := New(Module{})
	a.SetGlobalPrefix("/api")
	a.UseFor("POST", "/items/:id", mark("route1"))
	a.Use(mark("global1"))
	a.UseFor("POST", "/items/:id", mark("route2"))
	a.Use(mark("global2"))
	h, err := a.handler([]route.Route{
		{
			Path: "POST /items/:id",
			NewInput: func() any {
				events = append(events, "bind")
				return &struct{}{}
			},
			Invoke: func(context.Context, any) (any, error) {
				events = append(events, "call")
				return "ok", nil
			},
		},
		route.Of("/items/:id", func(context.Context, struct{}) (string, error) { return "ok", nil }),
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, method := range []string{"POST", "GET"} {
		events = nil
		req := httptest.NewRequest(method, "/api/items/1", strings.NewReader("{}"))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		want := []string{"global1", "global2", "-global2", "-global1"}
		if method == "POST" {
			want = []string{"global1", "global2", "route1", "route2", "bind", "call", "-route2", "-route1", "-global2", "-global1"}
		}
		if !slices.Equal(events, want) || w.Body.String() != `"ok"` {
			t.Fatalf("%s %v %s", method, events, w.Body.String())
		}
	}
}

type countedBody struct{ reads int }

func (b *countedBody) Read([]byte) (int, error) { b.reads++; return 0, context.Canceled }

func TestMiddlewareAbort(t *testing.T) {
	for _, global := range []bool{true, false} {
		var events []string
		stop := func(c *gin.Context) {
			events = append(events, "stop")
			c.AbortWithStatusJSON(403, gin.H{"code": "STOP"})
		}
		a := New(Module{})
		a.Use(func(c *gin.Context) {
			events = append(events, "enter")
			c.Next()
			events = append(events, "exit")
		})
		if global {
			a.Use(stop)
		} else {
			a.UseFor("POST", "/items", stop)
		}
		a.UseFor("POST", "/items", func(*gin.Context) { t.Error("ran after abort") })
		h, err := a.handler([]route.Route{{
			Path: "POST /items",
			NewInput: func() any {
				t.Error("bound")
				return &struct{}{}
			},
			Invoke: func(context.Context, any) (any, error) {
				t.Error("called")
				return nil, nil
			},
		}})
		if err != nil {
			t.Fatal(err)
		}
		body := new(countedBody)
		req := httptest.NewRequest("POST", "/items", body)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if body.reads != 0 || w.Code != 403 || w.Body.String() != `{"code":"STOP"}` || !slices.Equal(events, []string{"enter", "stop", "exit"}) {
			t.Fatalf("%v %d %d %s", events, body.reads, w.Code, w.Body.String())
		}
	}
}

func TestMiddlewareCancellation(t *testing.T) {
	type key struct{}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	a := New(Module{})
	a.Use(func(c *gin.Context) {
		c.Request = c.Request.WithContext(context.WithValue(c.Request.Context(), key{}, "request"))
		c.Next()
	})
	a.UseFor("GET", "/a", func(c *gin.Context) { cancel(); c.Next() })
	h, err := a.handler([]route.Route{route.Of("/a", func(ctx context.Context, _ struct{}) (string, error) {
		if ctx.Err() != context.Canceled || ctx.Value(key{}) != "request" {
			t.Error("lost cancellation or request value")
		}
		return "ok", nil
	})})
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequestWithContext(ctx, http.MethodGet, "/a", nil))
	if w.Code != 200 || w.Body.String() != `"ok"` {
		t.Fatal(w)
	}
}

func TestMiddlewareResponse(t *testing.T) {
	for _, tc := range []struct {
		name          string
		fn            gin.HandlerFunc
		status, calls int
		body          string
	}{
		{"panic", func(*gin.Context) { panic("secret") }, 500, 0, `{"code":"INTERNAL"}`},
		{"after", func(c *gin.Context) { c.Next(); panic("secret") }, 200, 1, `"ok"`},
		{"written", func(c *gin.Context) { c.JSON(409, "done"); panic("secret") }, 409, 0, `"done"`},
		{"early", func(c *gin.Context) { c.JSON(409, "done") }, 409, 0, `"done"`},
	} {
		for _, scope := range []string{"global", "route"} {
			t.Run(tc.name+"/"+scope, func(t *testing.T) {
				t.Parallel()
				a := New(Module{})
				if scope == "global" {
					a.Use(tc.fn)
				} else {
					a.UseFor("GET", "/a", tc.fn)
				}
				calls := 0
				r := route.Of("/a", func(context.Context, struct{}) (string, error) {
					calls++
					return "ok", nil
				})
				h, err := a.handler([]route.Route{r})
				if err != nil {
					t.Fatal(err)
				}
				checkResponse(t, h, "GET", "/a", tc.status, tc.body)
				if calls != tc.calls {
					t.Fatal(calls)
				}
			})
		}
	}
}

func TestMiddlewareRegistration(t *testing.T) {
	routes := []route.Route{route.Of("/a", func(context.Context, struct{}) (string, error) { return "", nil })}
	noop := func(*gin.Context) {}
	for _, configure := range []func(*App){
		func(a *App) { a.Use(nil) },
		func(a *App) { a.UseFor("GET", "/a", nil) },
		func(a *App) { a.UseFor("POST", "/a", noop) },
		func(a *App) {
			for range 70 {
				a.Use(noop)
			}
		},
		func(a *App) {
			for range 70 {
				a.UseFor("GET", "/a", noop)
			}
		},
	} {
		a := New(Module{})
		configure(a)
		if _, err := a.handler(routes); err == nil {
			t.Fatal("accepted invalid registration")
		}
	}
}
