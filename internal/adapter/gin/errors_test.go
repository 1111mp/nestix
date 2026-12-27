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
