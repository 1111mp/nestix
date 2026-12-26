package gin

import (
	"net/http"
	"time"

	"github.com/1111mp/nestix/internal/launch"
	"github.com/gin-gonic/gin"
)

type development struct {
	engine *gin.Engine
	log    launch.Development
}

func (d *development) DevLog() *launch.Development { return &d.log }

// Gin's automatic redirects bypass middleware. Observe the final response
// outside Gin and take only the matched template from the request.
func (d *development) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	started := time.Now()
	out := response{w, http.StatusOK}
	r = r.WithContext(r.Context())
	r.Pattern = ""
	d.engine.ServeHTTP(&out, r)
	d.log.Record(launch.Access{Method: r.Method, Pattern: r.Pattern, Status: out.status, Elapsed: time.Since(started)})
}

type response struct {
	http.ResponseWriter
	status int
}

func (w *response) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func (w *response) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}
