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

type testPipe struct{}

func (*testPipe) Transform(context.Context, any, route.ArgumentMetadata) error { return nil }

func TestNilPipePreventsListen(t *testing.T) {
	for name, pipe := range map[string]route.PipeTransform{"nil": nil, "typed nil": (*testPipe)(nil)} {
		t.Run(name, func(t *testing.T) {
			r := route.Of("POST /orders/:id", func(context.Context, struct{}) (string, error) { return "", nil })
			r.Pipes = []route.PipeTransform{&testPipe{}, pipe}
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
			if err == nil || !strings.Contains(err.Error(), "nil pipe for POST /orders/:id") {
				t.Fatalf("unexpected startup result: %v", err)
			}
		})
	}
}
