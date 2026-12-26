package gin

import (
	"bytes"
	"context"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/1111mp/nestix/internal/launch"
	"github.com/1111mp/nestix/route"
	"github.com/gin-gonic/gin"
)

func TestDevDebug(t *testing.T) {
	t.Setenv(launch.Marker, "dev")
	t.Setenv(launch.ReadyMarker, "1")
	mode, writer := gin.Mode(), gin.DefaultWriter
	debug, routes := gin.DebugPrintFunc, gin.DebugPrintRouteFunc
	defer func() {
		gin.SetMode(mode)
		gin.DefaultWriter, gin.DebugPrintFunc, gin.DebugPrintRouteFunc = writer, debug, routes
	}()
	gin.SetMode(gin.DebugMode)
	var logs bytes.Buffer
	gin.DefaultWriter, gin.DebugPrintFunc, gin.DebugPrintRouteFunc = &logs, devDebug, nil
	r := route.Of("/users/:id", func(context.Context, struct{}) (string, error) { return "", nil })
	build := func() {
		h, err := Build("", []route.Route{r})
		if err != nil {
			t.Error(err)
			return
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/users/private/?secret=value", nil))
		if w.Code != 301 || w.Header().Get("Location") != "/users/private?secret=value" {
			t.Errorf("unexpected redirect: %d %v", w.Code, w.Header())
		}
	}
	build()
	if logs.Len() != 0 {
		t.Fatal(logs.String())
	}

	// Only the independent engine writes to logs while Nestix builds and
	// redirects concurrently. Swapping global hooks here would race.
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(build)
	}
	other := gin.Default()
	other.GET("/users/:id", func(*gin.Context) {})
	other.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/users/other/?q=ok", nil))
	wg.Wait()
	for _, want := range []string{modeWarning, "Creating an Engine", "/users/:id", "redirecting request 301:", "other?q=ok"} {
		if strings.Count(logs.String(), want) != 1 {
			t.Errorf("expected %q once in %s", want, logs.String())
		}
	}

	var seen []string
	gin.DebugPrintRouteFunc = func(method, path, _ string, _ int) { seen = append(seen, method+" "+path) }
	build()
	if len(seen) != 1 || seen[0] != "GET /users/:id" {
		t.Fatal(seen)
	}
	gin.DebugPrintFunc = func(format string, _ ...any) { seen = append(seen, format) }
	build()
	if len(seen) != 4 || seen[1] != modeWarning || seen[2] != seen[0] || !strings.HasPrefix(seen[3], "redirecting request") {
		t.Fatal(seen)
	}
}
