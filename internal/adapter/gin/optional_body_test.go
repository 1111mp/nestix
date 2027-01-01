package gin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/1111mp/nestix/route"
	g "github.com/gin-gonic/gin"
)

func TestWriteWithoutBody(t *testing.T) {
	for _, method := range []string{"POST", "PUT"} {
		type input struct {
			ID string `uri:"id"`
			Q  string `query:"q"`
		}
		r := route.Of(method+" /items/:id", func(_ context.Context, in input) (string, error) { return in.ID + in.Q, nil })
		h, err := Build("", []route.Route{r})
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(method, "/items/42?q=x", nil)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != 200 || w.Body.String() != `"42x"` {
			t.Fatalf("%s: %d %s", method, w.Code, w.Body)
		}
	}
}
func TestAbsentBodyStillValidates(t *testing.T) {
	type input struct {
		Name string `json:"name" binding:"required"`
	}
	h, err := Build("", []route.Route{route.Of("POST /items", func(context.Context, input) (string, error) {
		t.Fatal("invalid DTO reached controller")
		return "", nil
	})})
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/items", nil))
	if w.Code != 400 {
		t.Fatal(w.Code)
	}
}
func TestDecoderJSONContract(t *testing.T) {
	for _, body := range []string{`{}`, ` {} `, `{}{}`, `null`, `[]`, `{`, `{} trailing`, strings.Repeat(" ", 1<<20+1)} {
		statuses := make([]bool, 0, 2)
		for _, bind := range []func(*g.Context, any) error{bindJSON, decoderJSON} {
			req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			c := &g.Context{Request: req}
			statuses = append(statuses, bind(c, &struct{}{}) == nil)
		}
		if statuses[0] != statuses[1] {
			t.Fatalf("different acceptance for %.30q", body)
		}
	}
}
