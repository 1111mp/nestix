package runtime

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	adapter "github.com/1111mp/nestix/internal/adapter/gin"
	"github.com/1111mp/nestix/route"
)

func TestInvalidResponsePreventsListen(t *testing.T) {
	for name, response := range map[string]route.Response{
		"@HttpCode": {Status: 404},
		"@Header":   {Headers: [][2]string{{"location", "/other"}}},
		"@Redirect": {Status: 302, Redirect: "//other.example"},
	} {
		t.Run(name, func(t *testing.T) {
			r := route.Of("POST /orders/:id", func(context.Context, struct{}) (string, error) { return "", nil }).WithResponse(response)
			server := NewHTTP("127.0.0.1:0", func() (http.Handler, error) {
				return adapter.Build("", []route.Route{r})
			})
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			err := server.Run(ctx)
			select {
			case addr := <-server.listening:
				t.Fatalf("unexpected listener at %s", addr)
			default:
			}
			if err == nil || !strings.Contains(err.Error(), "POST /orders/:id") || !strings.Contains(err.Error(), name) {
				t.Fatalf("unexpected startup result: %v", err)
			}
		})
	}
}
