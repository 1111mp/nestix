package gin

import (
	"context"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"

	"github.com/1111mp/nestix/route"
)

type pipeInput struct {
	Raw string `uri:"id"`
	ID  int    `uri:"-" binding:"gt=0"`
}

type parseID struct{}

func (*parseID) Transform(_ context.Context, input any, _ route.ArgumentMetadata) error {
	in := input.(*pipeInput)
	id, err := strconv.Atoi(in.Raw)
	in.ID = id
	return err
}

func TestSharedPipeConcurrentInputs(t *testing.T) {
	r := route.Of("/orders/:id", func(_ context.Context, in pipeInput) (int, error) { return in.ID, nil })
	r.Pipes = []route.PipeTransform{&parseID{}}
	handler, err := Build("", []route.Route{r})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := range 64 {
		wg.Go(func() {
			id := strconv.Itoa(i + 1)
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, httptest.NewRequest("GET", "/orders/"+id, nil))
			if w.Code != 200 || w.Body.String() != id {
				t.Errorf("id %s: got %d %s", id, w.Code, w.Body.String())
			}
		})
	}
	wg.Wait()
}
