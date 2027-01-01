package gin

import (
	"context"
	"fmt"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/1111mp/nestix/route"
	"github.com/gin-gonic/gin"
)

func TestStringPlanSources(t *testing.T) {
	type input struct {
		ID       string `uri:"id"`
		Q        string `query:"q" uri:"id"`
		Empty    string `query:"empty"`
		Missing  string `query:"missing"`
		Absent   string
		Untagged string `query:"-"`
		Skip     string `uri:"-"`
	}
	var plan fieldPlan
	c := &gin.Context{Request: httptest.NewRequest("GET", "/?q=a%2Fb&q=c&empty=&empty=x", nil), Params: gin.Params{
		{Key: "id", Value: "old"}, {Key: "id", Value: "new"}, {Key: "Untagged", Value: ""}, {Key: "Skip", Value: "bad"},
	}}
	seed := input{"json", "json", "json", "json", "json", "json", "json"}
	in := seed
	if err := plan.bind(c, &in); err != nil {
		t.Fatal(err)
	}
	if len(plan.queryStrings) == 0 || len(plan.paths) == 0 || in != (input{"new", "a/b", "", "", "json", "json", "json"}) {
		t.Fatalf("unexpected result: %+v", in)
	}
	c.Request.URL.RawQuery = "q=%zz"
	in = seed
	if err := plan.bind(c, &in); err == nil || in != seed {
		t.Fatalf("malformed query: %+v, %v", in, err)
	}
}

type customString string

func (s *customString) UnmarshalParam(v string) error {
	*s = customString(strings.ToUpper(v))
	return nil
}

func TestStringPlanFallback(t *testing.T) {
	type nested struct {
		ID string `uri:"id"`
	}
	type input struct {
		ID    customString `uri:"id"`
		Q     *string      `query:"q"`
		Child nested
	}
	c := &gin.Context{Request: httptest.NewRequest("GET", "/?q=x", nil), Params: gin.Params{{Key: "id", Value: "abc"}}}
	var in input
	var p fieldPlan
	if err := p.bind(c, &in); err != nil || in.ID != "ABC" || in.Child.ID != "" || in.Q == nil || *in.Q != "x" {
		t.Fatalf("%+v %v", in, err)
	}
	for _, v := range []any{struct {
		X string `query:"q,default=x"`
	}{}, struct{ X customString }{}, struct{ X *string }{}, struct{ X nested }{}, struct {
		X string `uri:"id,default=x"`
	}{}} {
		var plan fieldPlan
		plan.init(reflect.TypeOf(v))
		if len(plan.queryStrings)+len(plan.paths) != 0 {
			t.Fatalf("expected general binding for %T", v)
		}
	}
}

func TestStringPlanConcurrent(t *testing.T) {
	h, err := Build("", []route.Route{route.Of("/orders/:id", func(_ context.Context, in comparisonInput) (string, error) { return in.ID + "/" + in.Expand, nil })})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := range 64 {
		wg.Go(func() {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest("GET", fmt.Sprintf("/orders/%d?expand=%d", i, i+1), nil))
			if w.Code != 200 || w.Body.String() != fmt.Sprintf(`"%d/%d"`, i, i+1) {
				t.Errorf("request %d: %v", i, w)
			}
		})
	}
	wg.Wait()
}

func TestStringPathAllocations(t *testing.T) {
	var p fieldPlan
	var in struct {
		ID string `uri:"id"`
	}
	c := &gin.Context{Params: gin.Params{{Key: "id", Value: "42"}}}
	n := testing.AllocsPerRun(100, func() {
		if err := p.bind(c, &in); err != nil {
			t.Fatal(err)
		}
	})
	if n != 0 || in.ID != "42" {
		t.Fatalf("path binding: %v allocations, ID %q", n, in.ID)
	}
}

func TestStringQueryMatchesParseQuery(t *testing.T) {
	type input struct {
		ID    string `uri:"id"`
		Q     string `query:"q"`
		Alias string `query:"q"`
		Other string `query:"other"`
	}
	c := &gin.Context{Request: httptest.NewRequest("GET", "/", nil), Params: gin.Params{{Key: "id", Value: "42"}}}
	var plan fieldPlan
	seed := input{"body", "body", "body", "body"}
	check := func(raw string) {
		t.Helper()
		c.Request.URL.RawQuery = raw
		values, parseErr := url.ParseQuery(raw)
		got, want := seed, seed
		if parseErr == nil {
			want = input{"42", values.Get("q"), values.Get("q"), values.Get("other")}
		}
		err := plan.bind(c, &got)
		if (err == nil) != (parseErr == nil) || got != want {
			t.Fatalf("%q: got %+v, %v; want %+v, %v", raw, got, err, want, parseErr)
		}
	}
	for _, raw := range []string{"", "q", "q=", "=x", "q=a=b", "q=a+b", "%71=%26%3B", "other=中文", "q=one&q=two", "q=x&other=y", "q=x;y", "%zz=x", "unused=%zz", "q=x&unused=%zz", "q=" + strings.Repeat("a", 62), "q=" + strings.Repeat("a", 63)} {
		check(raw)
	}
	t.Setenv("GODEBUG", "urlmaxqueryparams=1")
	check("q=x")
	check("q=x&q=y")
}
