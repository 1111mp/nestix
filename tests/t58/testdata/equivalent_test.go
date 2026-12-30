package gin

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strconv"
	"testing"

	"github.com/1111mp/nestix/route"
	g "github.com/gin-gonic/gin"
)

// Mirror the old route.Of benchmark's request semantics without dispatch.
func equivalentHandler(scenario string) http.Handler {
	path := "/orders/:id"
	if scenario == "Simple" {
		path = "/probe"
	}
	h := g.New()
	h.Use(recoverRequest)
	h.GET(path, func(c *g.Context) {
		ctx := route.Route{}.RequestContext(c.Request, c.FullPath())
		if scenario != "Read" {
			if err := validateInput(&struct{}{}); err != nil {
				panic(err)
			}
			c.JSON(200, "ok")
			return
		}
		q, err := url.ParseQuery(c.Request.URL.RawQuery)
		in := &comparisonInput{ID: c.Param("id"), Expand: q.Get("expand")}
		if err != nil || validateInput(in) != nil {
			writeError(c, &route.Error{Status: 400, Code: "INVALID_ARGUMENT"})
			return
		}
		ex, _ := route.ExecutionFrom(ctx)
		out, err := comparisonResult(in.ID, in.Expand, ex.Request().Header.Get("Accept"))
		if err != nil {
			respondError(c, nil, err)
			return
		}
		c.JSON(200, out)
	})
	return h
}

func TestEquivalentResponses(t *testing.T) {
	for _, scenario := range []string{"Simple", "Unread", "Read"} {
		native, framework := comparisonHandlers(t, scenario)
		for _, query := range []string{"expand=items", "expand=%zz", "", "expand=i%74ems&expand=x"} {
			var want *httptest.ResponseRecorder
			for i, h := range []http.Handler{native, framework, equivalentHandler(scenario)} {
				req := comparisonRequest(scenario)
				req.URL.RawQuery = query
				w := httptest.NewRecorder()
				h.ServeHTTP(w, req)
				// The historical c.JSON baselines omit Content-Length. Check
				// that known difference explicitly before comparing other fields.
				length := ""
				if i == 1 && w.Code == 200 {
					length = strconv.Itoa(w.Body.Len())
				}
				if w.Header().Get("Content-Length") != length {
					t.Fatalf("%s handler %d: unexpected Content-Length %v", scenario, i, w.Header())
				}
				w.Header().Del("Content-Length")
				if want != nil && (w.Code != want.Code || w.Body.String() != want.Body.String() || !reflect.DeepEqual(w.Header(), want.Header())) {
					t.Fatalf("%s %q: %v vs %v", scenario, query, w, want)
				}
				want = w
			}
		}
	}
}

func BenchmarkEquivalent(b *testing.B) {
	for _, scenario := range []string{"Simple", "Unread", "Read"} {
		h := equivalentHandler(scenario)
		b.Run(scenario, func(b *testing.B) {
			req := comparisonRequest(scenario)
			w := &discardResponse{header: make(http.Header)}
			h.ServeHTTP(w, req)
			b.ReportAllocs()
			for b.Loop() {
				clear(w.header)
				h.ServeHTTP(w, req)
			}
		})
	}
}
