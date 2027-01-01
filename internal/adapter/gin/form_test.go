package gin

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/1111mp/nestix/route"
	g "github.com/gin-gonic/gin"
)

type formInput struct {
	ID      string   `uri:"id" json:"-"`
	Q       string   `query:"q" json:"-"`
	Name    string   `form:"name" json:"name" binding:"required"`
	Tags    []string `form:"tag" json:"tags"`
	Count   int      `form:"count" json:"count"`
	Flag    *bool    `form:"flag" json:"flag"`
	Unbound string
}

func (formInput) Validate() error { return nil }

func TestFormBinding(t *testing.T) {
	for _, method := range []string{"GET", "POST", "PUT", "DELETE"} {
		r := route.Of(method+" /:id", func(_ context.Context, in formInput) (string, error) {
			if in.ID != "42" || in.Q != "yes" || in.Name != "Ada" || strings.Join(in.Tags, ",") != "a,b" || in.Count != 2 || in.Flag == nil || *in.Flag || in.Unbound != "" {
				return "", fmt.Errorf("unexpected input %+v", in)
			}
			return "ok", nil
		})
		h, err := Build("", []route.Route{r})
		if err != nil {
			t.Fatal(err)
		}
		for _, ct := range []string{g.MIMEPOSTForm, g.MIMEJSON} {
			body := "name=Ada&tag=a&tag=b&count=2&flag=false&ID=fake&Q=fake&Unbound=attack"
			if ct == g.MIMEJSON {
				body = `{"name":"Ada","tags":["a","b"],"count":2,"flag":false}`
			}
			req := httptest.NewRequest(method, "/42?q=yes&name=attack", strings.NewReader(body))
			req.Header.Set("Content-Type", ct+"; charset=utf-8")
			// The framework must not bind from cached or merged form values.
			req.PostForm = url.Values{"name": {"cached"}}
			req.Form = url.Values{"name": {"cached"}}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			if w.Code != 200 || w.Body.String() != `"ok"` {
				t.Fatalf("%s %s: %d %s", method, ct, w.Code, w.Body)
			}
		}
	}
}

func TestFormErrorsAndLimits(t *testing.T) {
	r := route.Of("POST /", func(_ context.Context, in formInput) (string, error) { return in.Name, nil })
	h, err := BuildWithMapper("", []route.Route{r}, nil, Middleware{BodyLimit: 16})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		body, ct string
		status   int
	}{
		{"name=Ada", g.MIMEPOSTForm, 200},
		{"name=Ada&count=x", g.MIMEPOSTForm, 400},
		{"name=%zz", g.MIMEPOSTForm, 400},
		{"name=Ada;bad=x", g.MIMEPOSTForm, 400},
		{"", g.MIMEPOSTForm, 400},
		{"name=", g.MIMEPOSTForm, 400},
		{"name=Ada", "text/plain", 415},
		{"name=Ada", g.MIMEMultipartPOSTForm, 415},
		{"name=" + strings.Repeat("a", 11), g.MIMEPOSTForm, 200},
		{"name=" + strings.Repeat("a", 12), g.MIMEPOSTForm, 413},
	} {
		for _, unknown := range []bool{false, true} {
			req := httptest.NewRequest("POST", "/?name=query", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", tc.ct)
			if unknown {
				req.ContentLength = -1
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			if w.Code != tc.status {
				t.Fatalf("%q unknown=%v: %d %s", tc.body, unknown, w.Code, w.Body)
			}
		}
	}
}
func TestFormOnlyRejectsJSON(t *testing.T) {
	type input struct {
		Name string `form:"name"`
	}
	h, err := Build("", []route.Route{route.Of("POST /", func(_ context.Context, in input) (string, error) { return in.Name, nil })})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "/", strings.NewReader(`{"name":"Ada"}`))
	req.Header.Set("Content-Type", g.MIMEJSON)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 415 {
		t.Fatal(w.Code)
	}
}

type formPipe struct{}

func (formPipe) Transform(_ context.Context, in any, _ route.ArgumentMetadata) error {
	in.(*formInput).Name = strings.TrimSpace(in.(*formInput).Name)
	return nil
}
func TestFormPipelineConcurrent(t *testing.T) {
	r := route.Of("POST /", func(_ context.Context, in formInput) (string, error) { return in.Name, nil })
	r.Pipes = []route.PipeTransform{formPipe{}}
	h, err := Build("", []route.Route{r})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Go(func() {
			name := fmt.Sprint(i)
			req := httptest.NewRequest("POST", "/", strings.NewReader("name=+"+name+"+"))
			req.Header.Set("Content-Type", g.MIMEPOSTForm)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			if w.Code != 200 || w.Body.String() != fmt.Sprintf("%q", name) {
				t.Errorf("%d %s", w.Code, w.Body)
			}
		})
	}
	wg.Wait()
	req := httptest.NewRequest("POST", "/", strings.NewReader("name=+++"))
	req.Header.Set("Content-Type", g.MIMEPOSTForm)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 400 {
		t.Fatal(w.Code)
	}
}
func TestLargeFormAndSkippedBody(t *testing.T) {
	type input struct {
		Name string `form:"name"`
	}
	h, err := BuildWithMapper("", []route.Route{route.Of("POST /", func(_ context.Context, in input) (int, error) { return len(in.Name), nil })}, nil, Middleware{BodyLimit: 2 << 20})
	if err != nil {
		t.Fatal(err)
	}
	payload := "name=" + strings.Repeat("x", 1<<20)
	req := httptest.NewRequest("POST", "/", strings.NewReader(payload))
	req.Header.Set("Content-Type", g.MIMEPOSTForm)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 200 || w.Body.String() != "1048576" {
		t.Fatal(w.Code, w.Body)
	}
	raw := route.Of("POST /", func(ctx context.Context, _ struct{}) (string, error) {
		ex, _ := route.ExecutionFrom(ctx)
		data, err := io.ReadAll(ex.Request().Body)
		return string(data), err
	})
	h, err = BuildWithMapper("", []route.Route{raw}, nil, Middleware{BodyLimit: 1})
	if err != nil {
		t.Fatal(err)
	}
	req = httptest.NewRequest(http.MethodPost, "/", strings.NewReader("raw"))
	req.Header.Set("Content-Type", g.MIMEPOSTForm)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 200 || w.Body.String() != `"raw"` {
		t.Fatal(w.Code, w.Body)
	}
}
