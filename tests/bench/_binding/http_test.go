package main

import (
	"context"
	"encoding/json"
	"github.com/1111mp/nestix"
	adapter "github.com/1111mp/nestix/internal/adapter/gin"
	"github.com/1111mp/nestix/route"
	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strconv"
	"testing"
)

type scenario struct {
	name, path, query, want string
	status                  int
}

var cases = []scenario{
	{"Simple", "simple", "", "ok", 200}, {"Unread", "unread", "expand=items", "ok", 200},
	{"Path", "path", "expand=items", "42", 200}, {"Query", "query", "expand=items", "items", 200},
	{"DTO", "dto", "expand=items", "42/items", 200}, {"Validate", "validate", "expand=items", "items", 200},
	{"MultiQuery", "dto", "expand=items&other=y", "42/items", 200},
	{"RepeatQuery", "dto", "expand=items&expand=x", "42/items", 200},
	{"EscapedQuery", "dto", "expand=i%74ems", "42/items", 200},
	{"Request", "request", "expand=items", "GET", 200}, {"Header", "header", "expand=items", "application/json", 200},
	{"Twice", "twice", "expand=items", "application/json", 200},
	{"MultiUnread", "unread", "expand=items", "ok", 200},
	{"MultiHeader", "header", "expand=items", "application/json", 200},
	{"MultiTwice", "twice", "expand=items", "application/json", 200},
	{"Read", "read", "expand=items", "42/items/application/json", 200},
	{"Malformed", "read", "expand=%zz", "", 400}, {"Invalid", "validate", "expand=other", "", 400},
	{"Missing", "read", "", "", 400},
}

func (s scenario) req() *http.Request {
	p := "/orders/" + s.path
	if s.path == "simple" {
		return httptest.NewRequest("GET", p, nil)
	}
	r := httptest.NewRequest("GET", p+"/42?"+s.query, nil)
	r.Header.Set("Authorization", "Bearer example")
	r.Header.Set("Accept", "application/json")
	switch s.name {
	case "MultiUnread", "MultiHeader", "MultiTwice":
		r.Header.Add("Accept", "text/plain")
	}
	return r
}
func ginHandler(equiv bool) http.Handler {
	g := gin.New()
	g.Use(adapter.BenchmarkRecovery)
	seen := map[string]bool{}
	for _, s := range cases {
		if seen[s.path] {
			continue
		}
		seen[s.path] = true
		path := "/orders/" + s.path
		if s.path != "simple" {
			path += "/:id"
		}
		g.GET(path, func(c *gin.Context) {
			var ctx context.Context
			if equiv {
				ctx = route.Route{}.RequestContext(c.Request, c.FullPath())
			}
			fail := func() { adapter.BenchmarkError(c, nil, &route.Error{Status: 400, Code: "INVALID_ARGUMENT"}) }
			var expand string
			switch s.path {
			case "query", "dto", "read", "validate":
				q, err := url.ParseQuery(c.Request.URL.RawQuery)
				if err != nil {
					fail()
					return
				}
				expand = q.Get("expand")
			}
			var id string
			if s.path == "path" || s.path == "dto" || s.path == "read" {
				id = c.Param("id")
			}
			var in any
			if equiv {
				switch s.path {
				case "path":
					in = &Path{id}
				case "query":
					in = &Query{expand}
				case "dto", "read":
					in = &DTO{id, expand}
				case "validate":
					in = &Checked{expand}
				default:
					in = &struct{}{}
				}
				if binding.Validator.ValidateStruct(in) != nil {
					fail()
					return
				}
				switch v := in.(type) {
				case *Path:
					id = v.ID
				case *Query:
					expand = v.Expand
				case *DTO:
					id, expand = v.ID, v.Expand
				case *Checked:
					expand = v.Expand
				}
			} else if s.path == "validate" && binding.Validator.ValidateStruct(&Checked{expand}) != nil {
				fail()
				return
			}
			var out string
			switch s.path {
			case "simple", "unread":
				out = "ok"
			case "path":
				out = id
			case "query", "validate":
				out = expand
			case "dto":
				out = id + "/" + expand
			case "twice":
				if equiv {
					ex, _ := route.ExecutionFrom(ctx)
					out = ex.Request().Header.Get("Accept")
					if out != ex.Request().Header.Get("Accept") {
						panic("inconsistent snapshot")
					}
				} else {
					out = c.Request.Header.Get("Accept")
					if out != c.Request.Header.Get("Accept") {
						panic("inconsistent header")
					}
				}
			case "request", "header", "read":
				r := c.Request
				if equiv {
					ex, _ := route.ExecutionFrom(ctx)
					r = ex.Request()
				}
				switch s.path {
				case "request":
					out = r.Method
				case "header":
					out = r.Header.Get("Accept")
				case "read":
					var err error
					out, err = result(id, expand, r.Header.Get("Accept"))
					if err != nil {
						adapter.BenchmarkError(c, nil, err)
						return
					}
				}
			}
			data, err := json.Marshal(out)
			if err != nil {
				panic(err)
			}
			c.Data(200, "application/json; charset=utf-8", data)
		})
	}
	return g
}
func generated(t testing.TB) http.Handler {
	h, err := nestix.New(AppModule).BenchmarkHandler()
	if err != nil {
		t.Fatal(err)
	}
	return h
}
func TestResponses(t *testing.T) {
	h := generated(t)
	for _, s := range append(cases, scenario{"Repeat", "read", "expand=i%74ems&expand=x", "42/items/application/json", 200}) {
		for i, handler := range []http.Handler{ginHandler(false), ginHandler(true), h} {
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, s.req())
			want := "\"" + s.want + "\""
			if s.status == 400 {
				want = `{"code":"INVALID_ARGUMENT"}`
			}
			headers := http.Header{"Content-Type": {"application/json; charset=utf-8"}}
			if s.status == 200 {
				headers.Set("Content-Length", strconv.Itoa(len(want)))
			}
			if w.Code != s.status || w.Body.String() != want || !reflect.DeepEqual(w.Header(), headers) {
				t.Fatalf("%s %d: %v", s.name, i, w)
			}
		}
	}
}

type discard struct{ h http.Header }

func (w *discard) Header() http.Header       { return w.h }
func (*discard) WriteHeader(int)             {}
func (*discard) Write(p []byte) (int, error) { return len(p), nil }
func BenchmarkHTTP(b *testing.B) {
	h := generated(b)
	for _, s := range cases {
		for _, impl := range []struct {
			name    string
			handler http.Handler
		}{{"Gin", ginHandler(false)}, {"Equivalent", ginHandler(true)}, {"Generated", h}} {
			b.Run(impl.name+"/"+s.name, func(b *testing.B) {
				req := s.req()
				w := &discard{make(http.Header)}
				impl.handler.ServeHTTP(w, req)
				b.ReportAllocs()
				for b.Loop() {
					clear(w.h)
					impl.handler.ServeHTTP(w, req)
				}
			})
		}
	}
}
