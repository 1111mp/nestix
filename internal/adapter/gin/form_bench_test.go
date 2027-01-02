package gin

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/1111mp/nestix/route"
	g "github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
)

type formBenchmarkInput struct {
	Name string   `json:"name" form:"name"`
	Tags []string `json:"tags" form:"tag"`
	Q    string   `query:"q" json:"-" form:"-"`
}

func formBenchmarkHandler(t testing.TB, native bool) http.Handler {
	if native {
		h := g.New()
		h.POST("/", func(c *g.Context) {
			values, err := readForm(c, 1<<20)
			if err != nil {
				respondError(c, nil, err, nil)
				return
			}
			var in formBenchmarkInput
			if err := binding.MapFormWithTag(&in, values, "form"); err != nil {
				c.Status(400)
				return
			}
			in.Q = c.Query("q")
			c.JSON(200, in.Name+"/"+strings.Join(in.Tags, ",")+"/"+in.Q)
		})
		return h
	}
	h, err := Build("", []route.Route{route.Of("POST /", func(_ context.Context, in formBenchmarkInput) (string, error) {
		return in.Name + "/" + strings.Join(in.Tags, ",") + "/" + in.Q, nil
	})})
	if err != nil {
		t.Fatal(err)
	}
	return h
}
func BenchmarkURLFormComparison(b *testing.B) {
	for _, native := range []bool{true, false} {
		name := "Framework"
		if native {
			name = "Gin"
		}
		b.Run(name, func(b *testing.B) {
			h := formBenchmarkHandler(b, native)
			payload := []byte("name=Ada&tag=a&tag=b")
			reader := bytes.NewReader(payload)
			req := httptest.NewRequest("POST", "/?q=yes", nil)
			req.Body = io.NopCloser(reader)
			req.ContentLength = int64(len(payload))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			w := &discardResponse{header: make(http.Header)}
			h.ServeHTTP(w, req)
			b.ReportAllocs()
			for b.Loop() {
				reader.Reset(payload)
				clear(w.header)
				h.ServeHTTP(w, req)
			}
		})
	}
}

func TestURLFormComparison(t *testing.T) {
	for _, native := range []bool{true, false} {
		h := formBenchmarkHandler(t, native)
		req := httptest.NewRequest("POST", "/?q=yes&name=attack", strings.NewReader("name=Ada&tag=a&tag=b"))
		req.Header.Set("Content-Type", g.MIMEPOSTForm)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != 200 || w.Body.String() != `"Ada/a,b/yes"` {
			t.Fatalf("native=%v: %d %s", native, w.Code, w.Body)
		}
	}
}
