package nestix

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/1111mp/nestix/route"
)

type trackedBody struct{ reads int }

func (b *trackedBody) Read([]byte) (int, error) { b.reads++; return 0, context.Canceled }
func (*trackedBody) Close() error               { return nil }

func TestSkipBodyFor(t *testing.T) {
	type params struct {
		ID string `uri:"id"`
		Q  string `query:"q" json:"-" binding:"required"`
	}
	a := New(Module{})
	a.SetGlobalPrefix("/api")
	a.SkipBodyFor("POST", "/ping")
	a.SkipBodyFor("PUT", "/items/:id")
	h, err := a.handler([]route.Route{
		route.Of("POST /ping", func(context.Context, struct{}) (string, error) { return "ok", nil }),
		route.Method("PUT /items/:id", "Update", struct{}{}, func(_ struct{}, _ context.Context, in params) (string, error) { return in.ID + in.Q, nil }),
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		method, path string
		status       int
		want         string
	}{
		{"POST", "/ping", 200, `"ok"`},
		{"PUT", "/items/7?q=x", 200, `"7x"`},
		{"PUT", "/items/7", 400, `{"code":"INVALID_ARGUMENT"}`},
	} {
		req := httptest.NewRequest(tc.method, "/api"+tc.path, nil)
		if tc.method == "PUT" {
			req.Header.Set("Content-Type", "application/json")
		}
		body := new(trackedBody)
		req.Body, req.ContentLength = body, -1
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if body.reads != 0 || w.Code != tc.status || w.Body.String() != tc.want {
			t.Errorf("%s: reads=%d, got %d %s", tc.path, body.reads, w.Code, w.Body.String())
		}
	}
}

func TestJSONBodyLimit(t *testing.T) {
	type input struct {
		ID string `uri:"id" json:"-"`
		Q  string `query:"q" json:"-"`
		V  string
	}
	save := func(_ context.Context, in input) (string, error) { return in.ID + in.Q + in.V, nil }
	const body = `{"V":"x"}`
	a := New(Module{})
	a.SetJSONBodyLimit(int64(len(body)))
	a.SetJSONBodyLimitFor("PUT", "/items/:id", int64(len(body)+2))
	h, err := a.handler([]route.Route{route.Of("POST /items/:id", save), route.Of("PUT /items/:id", save)})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		method, body string
		length       int64
		status       int
	}{
		{"POST", body, -1, 200},
		{"POST", body + " ", -1, 413},
		{"POST", body + " ", 1, 413},
		{"PUT", body + "  ", -1, 200},
		{"PUT", body + "   ", -1, 413},
		{"PUT", body + "{}", 1, 400},
	} {
		req := httptest.NewRequest(tc.method, "/items/7?q=y", strings.NewReader(tc.body))
		req.ContentLength = tc.length
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != tc.status || w.Code == 200 && w.Body.String() != `"7yx"` {
			t.Errorf("%+v: got %d %s", tc, w.Code, w.Body.String())
		}
	}
}

type customBody struct{}

func (*customBody) UnmarshalJSON([]byte) error { return nil }

func TestInvalidBodyConfig(t *testing.T) {
	r := route.Of("POST /", func(context.Context, struct{}) (int, error) { return 1, nil })
	for name, configure := range map[string]func(*App){
		"global":   func(a *App) { a.SetJSONBodyLimit(0) },
		"route":    func(a *App) { a.SetJSONBodyLimitFor("POST", "/", -1) },
		"unknown":  func(a *App) { a.SkipBodyFor("POST", "/typo") },
		"conflict": func(a *App) { a.SkipBodyFor("POST", "/"); a.SetJSONBodyLimitFor("POST", "/", 1) },
	} {
		a := New(Module{})
		configure(a)
		if _, err := a.handler([]route.Route{r}); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
	type embedded struct{ V string }
	a := New(Module{})
	a.SkipBodyFor("POST", "/")
	for _, r := range []route.Route{
		{Path: r.Path, NewInput: func() any { t.Fatal("called at startup"); return nil }, Invoke: r.Invoke},
		route.Of(r.Path, func(context.Context, customBody) (int, error) { return 1, nil }),
		route.Of(r.Path, func(context.Context, struct{ embedded }) (int, error) { return 1, nil }),
		route.Of(r.Path, func(context.Context, struct {
			V string
			Q string `query:"q"`
		}) (int, error) {
			return 1, nil
		}),
		route.Of(r.Path, func(context.Context, struct {
			V string `uri:"id" json:"v"`
		}) (int, error) {
			return 1, nil
		}),
	} {
		if _, err := a.handler([]route.Route{r}); err == nil {
			t.Errorf("allowed skip for %v", r.InputType())
		}
	}
}
