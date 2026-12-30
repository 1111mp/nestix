package gin

import (
	"errors"
	"net/http/httptest"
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
