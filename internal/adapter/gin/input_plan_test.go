package gin

import (
	"context"
	"github.com/1111mp/nestix/route"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

type EmbeddedJSON struct {
	Name string `json:"name"`
}

func TestJSONInputDetection(t *testing.T) {
	for _, tc := range []struct {
		in   any
		want bool
	}{
		{struct{}{}, false}, {struct {
			ID int `uri:"id" json:"-"`
		}{}, false},
		{struct {
			Name string `json:"name"`
		}{}, true}, {struct{ EmbeddedJSON }{}, true},
		{struct{ *EmbeddedJSON }{}, true}, {struct {
			EmbeddedJSON `json:"-"`
		}{}, false},
		{struct{ Name string }{}, false},
	} {
		var p fieldPlan
		p.prepare(reflect.TypeOf(tc.in))
		if p.hasJSON != tc.want {
			t.Fatalf("%T: %v", tc.in, p.hasJSON)
		}
	}
}
func TestInputPlanIgnoresMethodAndUnusedBody(t *testing.T) {
	for _, method := range []string{"GET", "POST", "PUT", "DELETE"} {
		jsonRoute := route.Of(method+" /json", func(_ context.Context, in EmbeddedJSON) (string, error) { return in.Name, nil })
		rawRoute := route.Of(method+" /raw", func(ctx context.Context, _ struct{}) (string, error) {
			ex, _ := route.ExecutionFrom(ctx)
			if ex.Request().Body == nil {
				t.Fatal("body lost")
			}
			return "ok", nil
		})
		h, err := Build("", []route.Route{jsonRoute, rawRoute})
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range []string{"/json", "/raw"} {
			body, ct := `{"name":"Ada"}`, "application/json"
			if path == "/raw" {
				body, ct = "not json", "text/plain"
			}
			req := httptest.NewRequest(method, path, strings.NewReader(body))
			req.Header.Set("Content-Type", ct)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			if w.Code != 200 {
				t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
			}
		}
	}
}
