package gin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/1111mp/nestix/route"
	g "github.com/gin-gonic/gin"
)

// Reuse the header map and discard the body. Unlike ResponseRecorder this
// does not allocate a recorder, clone headers or grow a buffer per request.
type discardResponse struct{ header http.Header }

func (w *discardResponse) Header() http.Header       { return w.header }
func (*discardResponse) WriteHeader(int)             {}
func (*discardResponse) Write(p []byte) (int, error) { return len(p), nil }

type comparisonInput struct {
	ID     string `uri:"id"`
	Expand string `query:"expand"`
}

func comparisonResult(id, expand, accept string) (string, error) {
	if id == "" || expand == "" || accept == "" {
		return "", &route.Error{Status: 400, Code: "INVALID_ARGUMENT"}
	}
	return id + "/" + expand + "/" + accept, nil
}

func comparisonHandlers(t testing.TB, scenario string) (http.Handler, http.Handler) {
	t.Helper()
	path := "/orders/:id"
	if scenario == "Simple" {
		path = "/probe"
	}
	native := g.New()
	native.Use(recoverRequest)
	native.GET(path, func(c *g.Context) {
		if scenario != "Read" {
			c.JSON(200, "ok")
			return
		}
		q, err := url.ParseQuery(c.Request.URL.RawQuery)
		if err != nil {
			writeError(c, &route.Error{Status: 400, Code: "INVALID_ARGUMENT"}, nil)
			return
		}
		out, err := comparisonResult(c.Param("id"), q.Get("expand"), c.GetHeader("Accept"))
		if err != nil {
			respondError(c, nil, err, nil)
			return
		}
		c.JSON(200, out)
	})
	r := route.Of(path, func(context.Context, struct{}) (string, error) { return "ok", nil })
	if scenario == "Read" {
		r = route.Of(path, func(ctx context.Context, in comparisonInput) (string, error) {
			ex, _ := route.ExecutionFrom(ctx)
			return comparisonResult(in.ID, in.Expand, ex.Request().Header.Get("Accept"))
		})
	}
	h, err := Build("", []route.Route{r})
	if err != nil {
		t.Fatal(err)
	}
	return native, h
}

func comparisonRequest(scenario string) *http.Request {
	if scenario == "Simple" {
		return httptest.NewRequest("GET", "/probe", nil)
	}
	req := httptest.NewRequest("GET", "/orders/42?expand=items", nil)
	req.Header.Set("Authorization", "Bearer example")
	req.Header.Set("Accept", "application/json")
	return req
}

func TestComparisonResponses(t *testing.T) {
	for _, tc := range []struct {
		scenario, query, body string
		status                int
	}{
		{"Simple", "", `"ok"`, 200},
		{"Unread", "expand=items", `"ok"`, 200},
		{"Read", "expand=items", `"42/items/application/json"`, 200},
		{"Read", "expand=%zz", `{"code":"INVALID_ARGUMENT"}`, 400},
		{"Read", "", `{"code":"INVALID_ARGUMENT"}`, 400},
	} {
		native, nestix := comparisonHandlers(t, tc.scenario)
		for name, h := range map[string]http.Handler{"Gin": native, "Nestix": nestix} {
			req := comparisonRequest(tc.scenario)
			req.URL.RawQuery = tc.query
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			if w.Code != tc.status || w.Body.String() != tc.body || w.Header().Get("Content-Type") != "application/json; charset=utf-8" {
				t.Fatalf("%s %+v: %v", name, tc, w)
			}
		}
	}
}

func BenchmarkHTTPComparison(b *testing.B) {
	for _, scenario := range []string{"Simple", "Unread", "Read"} {
		native, nestix := comparisonHandlers(b, scenario)
		for _, impl := range []struct {
			name string
			h    http.Handler
		}{{"Gin", native}, {"Nestix", nestix}} {
			b.Run(scenario+"/"+impl.name, func(b *testing.B) {
				req := comparisonRequest(scenario)
				w := &discardResponse{header: make(http.Header)}
				impl.h.ServeHTTP(w, req)
				b.ReportAllocs()
				for b.Loop() {
					clear(w.header)
					impl.h.ServeHTTP(w, req)
				}
			})
		}
	}
}
