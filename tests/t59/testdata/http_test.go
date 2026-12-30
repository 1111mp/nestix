package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/1111mp/nestix"
	adapter "github.com/1111mp/nestix/internal/adapter/gin"
	"github.com/1111mp/nestix/route"
	"github.com/gin-gonic/gin"
)

type scenario struct {
	name, path, body, trace string
	status                  int
}

var cases = []scenario{
	{"Base", "base", "", "H", 200},
	{"Singleton", "singleton", "", "H", 200},
	{"Request", "request", "", "H", 200},
	{"Transient", "transient", "", "H", 200},
	{"Guard", "guard", "", "GH", 200},
	{"Pipe", "pipe", "", "PH", 200},
	{"Interceptor", "around", "", "IHi", 200},
	{"Filter", "filter", "", "H", 200},
	{"Body", "body", `{"item":"ok"}`, "H", 200},
	{"Order", "order", `{"item":" ok "}`, "GIPHi", 200},
	{"Reject", "guard", "", "G", 403},
	{"Error", "error", "", "HF", 409},
	{"OrderReject", "order", `{"item":" ok "}`, "GF", 403},
	{"OrderError", "order", `{"item":"duplicate"}`, "GIPHiF", 409},
	{"Invalid", "order", `{"item":" "}`, "GIPiF", 400},
}

func (s scenario) request() (*http.Request, *strings.Reader) {
	method := "GET"
	if s.body != "" {
		method = "POST"
	}
	reader := strings.NewReader(s.body)
	r := httptest.NewRequest(method, "/bench/"+s.path, reader)
	r.Header.Set("Content-Type", "application/json")
	if s.status != 403 {
		r.Header.Set("Authorization", "Bearer demo")
	}
	return r, reader
}

func manual(equivalent bool) http.Handler {
	g := gin.New()
	g.Use(adapter.BenchmarkRecovery)
	shared := NewShared()
	single := &Singleton{shared}
	trans := &Transient{NewToken()}
	seen := map[string]bool{}
	for _, s := range cases {
		path := s.path
		if seen[path] {
			continue
		}
		seen[path] = true
		req, _ := s.request()
		order := path == "order"
		guard := order || path == "guard"
		pipe := order || path == "pipe"
		around := order || path == "around"
		filter := order || path == "filter" || path == "error"
		g.Handle(req.Method, req.URL.Path, func(c *gin.Context) {
			ctx := c.Request.Context()
			if equivalent {
				ctx = route.Route{}.RequestContext(c.Request, c.FullPath())
			}
			fail := func(err error) {
				if filter {
					if e, ok := (&MapError{}).Catch(ctx, err); ok {
						err = e
					}
				}
				adapter.BenchmarkError(c, nil, err)
			}
			if guard {
				next, err := (&Auth{}).CanActivate(ctx, c.Request.Header)
				if err != nil {
					fail(err)
					return
				}
				ctx = next
			}
			run := func() (any, error) {
				var input any = &struct{}{}
				if s.body != "" {
					b := new(Body)
					input = b
					if equivalent {
						if err := adapter.BenchmarkBind(c, b); err != nil {
							return nil, err
						}
					} else if err := json.NewDecoder(c.Request.Body).Decode(b); err != nil {
						return nil, &route.Error{Status: 400, Code: "INVALID_ARGUMENT"}
					}
				}
				if pipe {
					meta := route.ArgumentMetadata{Metatype: reflect.TypeOf(input).Elem()}
					if err := (&Normalize{}).Transform(ctx, input, meta); err != nil {
						return nil, err
					}
				}
				if equivalent || s.body != "" {
					if adapter.BenchmarkValidate(input) != nil {
						return nil, &route.Error{Status: 400, Code: "INVALID_ARGUMENT"}
					}
				}
				switch path {
				case "singleton":
					return single.Get(ctx, struct{}{})
				case "transient":
					return trans.Get(ctx, struct{}{})
				case "request":
					return (&Request{NewLocal()}).Get(ctx, struct{}{})
				case "error":
					return (&Basic{}).Error(ctx, struct{}{})
				case "body":
					return (&Basic{}).Body(ctx, *input.(*Body))
				case "order":
					return (&Order{shared, NewLocal(), NewToken()}).Create(ctx, *input.(*Body))
				default:
					return (&Basic{}).Base(ctx, struct{}{})
				}
			}
			var out any
			var err error
			if around {
				out, err = (&Around{}).Intercept(ctx, run)
			} else {
				out, err = run()
			}
			if err != nil {
				fail(err)
				return
			}
			if equivalent {
				adapter.BenchmarkWrite(c, route.Response{}, out)
			} else {
				data, err := json.Marshal(out)
				if err != nil {
					panic(err)
				}
				c.Data(200, "application/json; charset=utf-8", data)
			}
		})
	}
	return g
}
func handlers(t testing.TB) map[string]http.Handler {
	h, err := nestix.New(AppModule).BenchmarkHandler()
	if err != nil {
		t.Fatal(err)
	}
	return map[string]http.Handler{"Gin": manual(false), "Equivalent": manual(true), "Generated": h}
}
func TestContract(t *testing.T) {
	defer func() { observe = nil }()
	for name, h := range handlers(t) {
		var shared *Shared
		var token *Token
		for _, s := range cases {
			var prev any
			for i := 0; i < 2; i++ {
				trace := ""
				var value any
				observe = func(stage string, v any) {
					trace += stage
					if stage == "H" {
						value = v
					}
				}
				r, _ := s.request()
				w := httptest.NewRecorder()
				h.ServeHTTP(w, r)
				want := map[int]string{200: `"ok"`, 403: `{"code":"DENIED"}`, 409: `{"code":"CONFLICT"}`, 400: `{"code":"INVALID_ARGUMENT"}`}[s.status]
				headers := http.Header{"Content-Type": {"application/json; charset=utf-8"}}
				if s.status == 200 {
					headers.Set("Content-Length", "4")
				}
				if w.Code != s.status || w.Body.String() != want || !reflect.DeepEqual(w.Header(), headers) || trace != s.trace {
					t.Fatalf("%s/%s: %v trace=%s", name, s.name, w, trace)
				}
				switch s.name {
				case "Singleton":
					shared = value.(*Shared)
					if shared == nil || i > 0 && value != prev {
						t.Fatal("singleton")
					}
				case "Transient":
					token = value.(*Token)
					if token == nil || i > 0 && value != prev {
						t.Fatal("singleton consumer")
					}
				case "Request":
					if value.(*Local) == nil || value == prev {
						t.Fatal("request")
					}
				case "Order":
					a := value.(*Order)
					if a.Shared != shared || a.Token == token {
						t.Fatal("dependencies")
					}
					if i > 0 {
						b := prev.(*Order)
						if a.Local == b.Local || a.Token == b.Token {
							t.Fatal("scoped consumer")
						}
					}
				}
				prev = value
			}
			t.Log(name, s.name, s.trace, s.status)
		}
	}
}

type discard struct{ h http.Header }

func (w *discard) Header() http.Header       { return w.h }
func (*discard) WriteHeader(int)             {}
func (*discard) Write(p []byte) (int, error) { return len(p), nil }
func BenchmarkHTTP(b *testing.B) {
	hs := handlers(b)
	for _, name := range []string{"Gin", "Equivalent", "Generated"} {
		h := hs[name]
		for _, s := range cases {
			b.Run(name+"/"+s.name, func(b *testing.B) {
				req, reader := s.request()
				w := &discard{make(http.Header)}
				h.ServeHTTP(w, req)
				b.ReportAllocs()
				for b.Loop() {
					clear(w.h)
					if s.body != "" {
						reader.Reset(s.body)
					}
					h.ServeHTTP(w, req)
				}
			})
		}
	}
}
