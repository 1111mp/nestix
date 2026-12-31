package gin_test

import (
	"context"
	"fmt"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/1111mp/nestix/internal/adapter/gin"
	"github.com/1111mp/nestix/route"
	"github.com/gin-gonic/gin/binding"
)

type validationCounter struct {
	binding.StructValidator
	count int
}

func (v *validationCounter) ValidateStruct(in any) error {
	v.count++
	return v.StructValidator.ValidateStruct(in)
}

func countValidations(t *testing.T) *validationCounter {
	t.Helper()
	counter := &validationCounter{StructValidator: binding.Validator}
	binding.Validator = counter
	t.Cleanup(func() { binding.Validator = counter.StructValidator })
	return counter
}

func TestMixedBinding(t *testing.T) {
	type input struct {
		ID     string `uri:"id" json:"id" binding:"required"`
		Name   string `json:"name" binding:"required"`
		Notify *bool  `query:"notify"`
		Tags   []int  `query:"tag"`
		Other  string `query:"Name"`
		Limit  int    `query:"limit" binding:"min=0"`
		Skip   string `query:"-" json:"skip"`
	}
	counter := countValidations(t)
	calls := 0
	r := route.Of("PUT /users/:id", func(_ context.Context, in input) (input, error) {
		calls++
		return in, nil
	})
	h, err := gin.Build("", []route.Route{r})
	if err != nil {
		t.Fatal(err)
	}
	const body = `{"name":"safe"}`
	limit := body + strings.Repeat(" ", (1<<20)-len(body))
	const ok = `{"id":"u1","name":"safe","Notify":null,"Tags":null,"Other":"","Limit":0,"skip":""}`
	const bad = `{"code":"INVALID_ARGUMENT"}`
	for _, tc := range []struct {
		name, query, body string
		status, checks    int
		want              string
	}{
		{"mixed", "notify=false&tag=2&tag=1&Name=allowed&name=x&ID=x&id=y&Skip=x&limit=3", `{"id":"fake","name":"safe","skip":"body"}`, 200, 1, `{"id":"u1","name":"safe","Notify":false,"Tags":[2,1],"Other":"allowed","Limit":3,"skip":"body"}`},
		{"absent", "", `{"name":"safe","Notify":true,"Tags":[1],"Limit":2}`, 200, 1, ok},
		{"required", "Name=attack&name=x", "{}", 400, 1, bad},
		{"validation", "limit=-1", body, 400, 1, bad},
		{"bool", "notify=bad", body, 400, 0, bad},
		{"slice", "tag=1&tag=x", body, 400, 0, bad},
		{"encoding", "tag=%zz", body, 400, 0, bad},
		{"empty", "", "", 400, 1, bad},
		{"malformed", "", `{"name":1}`, 400, 0, bad},
		{"exact", "", limit, 200, 1, ok},
		{"over", "notify=bad", limit + " ", 413, 0, `{"code":"BODY_TOO_LARGE"}`},
		{"sources", "", `{"name":"safe","Notify":"bad","id":false}`, 200, 1, ok},
	} {
		t.Run(tc.name, func(t *testing.T) {
			counter.count, calls = 0, 0
			req := httptest.NewRequest("PUT", "/users/u1?"+tc.query, strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			wantCalls := 0
			if tc.status == 200 {
				wantCalls = 1
			}
			if w.Code != tc.status || w.Body.String() != tc.want || calls != wantCalls || counter.count != tc.checks {
				t.Fatalf("HTTP %d %s calls=%d validations=%d", w.Code, w.Body, calls, counter.count)
			}
		})
	}
}

func TestConcurrentQueryBinding(t *testing.T) {
	type input struct {
		Number int `query:"n" binding:"required"`
		ID     int `uri:"Number" binding:"required"`
	}
	fn := func(_ context.Context, in input) ([2]int, error) { return [2]int{in.ID, in.Number}, nil }
	h, err := gin.Build("", []route.Route{route.Of("GET /items/:Number", fn), route.Of("DELETE /items/:Number", fn)})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for _, method := range []string{"GET", "DELETE"} {
		for n := 1; n <= 32; n++ {
			wg.Go(func() {
				w := httptest.NewRecorder()
				h.ServeHTTP(w, httptest.NewRequest(method, fmt.Sprintf("/items/77?n=%d", n), nil))
				if w.Code != 200 || w.Body.String() != fmt.Sprintf("[77,%d]", n) {
					t.Errorf("HTTP %d %s", w.Code, w.Body)
				}
			})
		}
	}
	wg.Wait()
}

func TestMixedURIConversionFailure(t *testing.T) {
	type input struct {
		ID     int   `uri:"id"`
		Notify *bool `query:"notify"`
	}
	counter := countValidations(t)
	r := route.Of("POST /users/:id", func(context.Context, input) (string, error) {
		t.Fatal("controller called after invalid path parameter")
		return "", nil
	})
	h, err := gin.Build("", []route.Route{r})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "/users/bad?notify=true", strings.NewReader(`{"ID":1}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 400 || w.Body.String() != `{"code":"INVALID_ARGUMENT"}` || counter.count != 0 {
		t.Fatalf("HTTP %d %s validations=%d", w.Code, w.Body, counter.count)
	}
}

type emptyInput struct{}

type emptyPipe struct{ calls int }

func (p *emptyPipe) Transform(_ context.Context, input any, _ route.ArgumentMetadata) error {
	_ = input.(*emptyInput)
	p.calls++
	return nil
}

func TestEmptyInputPipeline(t *testing.T) {
	counter := countValidations(t)
	pipe := new(emptyPipe)
	r := route.Of("PUT /items/:id", func(ctx context.Context, _ emptyInput) (string, error) {
		ex, ok := route.ExecutionFrom(ctx)
		if !ok || ex.Pattern() != "/items/:id" {
			t.Fatal("missing execution context")
		}
		return ex.Request().URL.Path, nil
	})
	r.Pipes = []route.PipeTransform{pipe}
	h, err := gin.Build("", []route.Route{r})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		body          string
		status, calls int
	}{
		{"{", 400, 0}, {"{}", 200, 1},
	} {
		req := httptest.NewRequest("PUT", "/items/7", strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != tc.status || pipe.calls != tc.calls || counter.count != tc.calls || (tc.status == 200 && w.Body.String() != `"/items/7"`) {
			t.Fatalf("response=%d %s pipe=%d validations=%d", w.Code, w.Body, pipe.calls, counter.count)
		}
	}
}

func TestConcurrentEmptyInputSnapshots(t *testing.T) {
	type key struct{}
	r := route.Of("/items/:id", func(ctx context.Context, _ struct{}) (string, error) {
		ex, ok := route.ExecutionFrom(ctx)
		if !ok {
			return "", fmt.Errorf("no execution context")
		}
		first := ex.Request()
		first.Header.Set("X-ID", "mutated")
		first.URL.Path = "/mutated"
		next := ex.Request()
		id := next.Header.Get("X-ID")
		if next.URL.Path != "/items/"+id || next.Context().Value(key{}) != id {
			return "", fmt.Errorf("inconsistent request %q", id)
		}
		return id, nil
	})
	h, err := gin.Build("", []route.Route{r})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := range 64 {
		wg.Go(func() {
			id := fmt.Sprint(i)
			req := httptest.NewRequestWithContext(context.WithValue(t.Context(), key{}, id), "GET", "/items/"+id, nil)
			req.Header.Set("X-ID", id)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			if w.Code != 200 || w.Body.String() != fmt.Sprintf("%q", id) || req.Header.Get("X-ID") != id || req.URL.Path != "/items/"+id {
				t.Errorf("id=%s response=%d %s", id, w.Code, w.Body)
			}
		})
	}
	wg.Wait()
}

type decodedInput struct{ called bool }

func (in *decodedInput) UnmarshalJSON([]byte) error {
	in.called = true
	return nil
}

func TestCustomJSONInput(t *testing.T) {
	r := route.Of("POST /", func(_ context.Context, in decodedInput) (bool, error) {
		return in.called, nil
	})
	h, err := gin.Build("", []route.Route{r})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		body, want string
	}{
		{"", "false"},
		{"{}", "true"},
		{"[]", "true"},
		{"{}[]", `{"code":"INVALID_ARGUMENT"}`},
	} {
		req := httptest.NewRequest("POST", "/", strings.NewReader(tc.body))
		req.ContentLength = -1
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Body.String() != tc.want {
			t.Errorf("body %q: got %s", tc.body, w.Body.String())
		}
	}
}

func TestEmbeddedBodySources(t *testing.T) {
	type BaseProbe struct{ Title string }
	type input struct {
		BaseProbe
		Role string `query:"role"`
		ID   int    `uri:"id"`
	}
	echo := func(_ context.Context, in input) (input, error) { return in, nil }
	h, err := gin.Build("", []route.Route{route.Of("PUT /", echo), route.Of("PUT /:id", echo)})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ path, body, want string }{
		{"/", `{"title":"ok","role":"body","id":9}`, `{"Title":"ok","Role":"","ID":0}`},
		{"/7?role=user", `{"title":"ok","role":false,"id":[]}`, `{"Title":"ok","Role":"user","ID":7}`},
	} {
		req := httptest.NewRequest("PUT", tc.path, strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != 200 || w.Body.String() != tc.want {
			t.Errorf("%s: HTTP %d %s", tc.path, w.Code, w.Body.String())
		}
	}
}

func TestMixedCustomDecoderRejected(t *testing.T) {
	type input struct {
		decodedInput
		Role string `query:"role" json:"-"`
	}
	r := route.Of("POST /", func(_ context.Context, in input) (bool, error) { return in.called, nil })
	h, err := gin.Build("", []route.Route{r})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "/?role=user", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 400 || w.Body.String() != `{"code":"INVALID_ARGUMENT"}` {
		t.Fatalf("HTTP %d %s", w.Code, w.Body.String())
	}
}
