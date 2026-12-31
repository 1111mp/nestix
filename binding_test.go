package nestix

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/1111mp/nestix/route"
)

func TestDefaultJSONParsing(t *testing.T) {
	type params struct {
		ID string `uri:"id"`
		Q  string `query:"q" binding:"required"`
	}
	ping := func(context.Context, struct{}) (string, error) { return "ok", nil }
	h, err := New(Module{}).handler([]route.Route{
		route.Of("POST /ping", ping),
		route.Of("GET /ping", ping),
		route.Method("PUT /items/:id", "Update", struct{}{}, func(_ struct{}, _ context.Context, in params) (string, error) { return in.ID + in.Q, nil }),
		route.Of("DELETE /items", func(_ context.Context, ids []int) (int, error) { return len(ids), nil }),
	})
	if err != nil {
		t.Fatal(err)
	}
	const media = "application/json"
	const bad = `{"code":"INVALID_ARGUMENT"}`
	for _, tc := range []struct {
		method, path, content, body string
		status                      int
		want                        string
	}{
		{"POST", "/ping", "", "", 200, `"ok"`},
		{"PUT", "/items/7?q=x", "", "", 200, `"7x"`},
		{"PUT", "/items/7", "", "", 400, bad},
		{"PUT", "/items/7?q=x", media, `{"Q":false,"ID":2}`, 200, `"7x"`},
		{"POST", "/ping", "text/plain", "{", 200, `"ok"`},
		{"POST", "/ping", media, "[]", 200, `"ok"`},
		{"POST", "/ping", media, " ", 400, bad},
		{"POST", "/ping", media, "{}{}", 400, bad},
		{"POST", "/ping", media, strings.Repeat(" ", 1<<20+1), 413, `{"code":"BODY_TOO_LARGE"}`},
		{"GET", "/ping", "Application/JSON; charset=utf-8", "{", 400, bad},
		{"DELETE", "/items", media, "[1,2]", 200, "2"},
	} {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		req.Header.Set("Content-Type", tc.content)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != tc.status || w.Body.String() != tc.want {
			t.Errorf("%s %s (%s, %d bytes): got %d %s", tc.method, tc.path, tc.content, len(tc.body), w.Code, w.Body.String())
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

func TestInvalidBodyConfig(t *testing.T) {
	r := route.Of("POST /", func(context.Context, struct{}) (int, error) { return 1, nil })
	for name, configure := range map[string]func(*App){
		"global":  func(a *App) { a.SetJSONBodyLimit(0) },
		"route":   func(a *App) { a.SetJSONBodyLimitFor("POST", "/", -1) },
		"unknown": func(a *App) { a.SetJSONBodyLimitFor("POST", "/typo", 1) },
	} {
		a := New(Module{})
		configure(a)
		if _, err := a.handler([]route.Route{r}); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
}
