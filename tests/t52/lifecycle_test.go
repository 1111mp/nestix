package t52

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	adapter "github.com/1111mp/nestix/internal/adapter/gin"
	"github.com/1111mp/nestix/route"
	"github.com/gin-gonic/gin"
)

type scenario struct{ Name, Trace string }

func TestLifecycle(t *testing.T) {
	cases := []scenario{
		{"ok", "middleware guard pre pipe controller post"},
		{"middleware", "middleware"},
		{"guard", "middleware guard"},
		{"deny", "middleware guard"},
		{"pre", "middleware guard pre"},
		{"pipe", "middleware guard pre pipe"},
		{"controller", "middleware guard pre pipe controller"},
		{"post", "middleware guard pre pipe controller post"},
		{"written", "middleware guard pre pipe controller write"},
	}
	for _, level := range []string{"global", "method", "class"} {
		for _, tc := range cases {
			modes := []string{"error", "panic"}
			switch tc.Name {
			case "ok", "deny":
				modes = []string{"control"}
			case "middleware":
				modes = []string{"panic"}
			}
			for _, mode := range modes {
				t.Run(level+"/"+tc.Name+"/"+mode, func(t *testing.T) {
					p := &probe{target: tc.Name, mode: mode}
					p.run(t, level, tc)
				})
			}
		}
	}
}

type probe struct {
	target, mode string
	trace        []string
	writer       gin.ResponseWriter
}

var failure = errors.New("private")

func (p *probe) step(name string) error {
	p.trace = append(p.trace, name)
	if p.target != name {
		return nil
	}
	return p.fail()
}

func (p *probe) fail() error {
	if p.mode == "panic" {
		panic("private")
	}
	return failure
}

func (p *probe) CanActivate(ctx context.Context, _ http.Header) (context.Context, error) {
	err := p.step("guard")
	if p.target == "deny" {
		return nil, &route.Error{Status: 403, Code: "DENIED"}
	}
	return ctx, err
}

func (p *probe) Transform(context.Context, any, route.ArgumentMetadata) error {
	return p.step("pipe")
}

func (p *probe) intercept(ctx context.Context, next route.Next) (any, error) {
	if err := p.step("pre"); err != nil {
		return nil, err
	}
	out, err := next()
	if err != nil {
		return nil, err
	}
	return out, p.step("post")
}

func (p *probe) handle(context.Context, struct{}) (any, error) {
	if err := p.step("controller"); err != nil {
		return nil, err
	}
	if p.target == "written" {
		p.trace = append(p.trace, "write")
		p.writer.WriteHeader(202)
		_, _ = p.writer.Write([]byte("first"))
		return nil, p.fail()
	}
	return map[string]string{"code": "ok"}, nil
}

func (p *probe) filter(t *testing.T, layer string) route.ExceptionFilter {
	return route.Catch(func(_ context.Context, err error) *route.Error {
		p.trace = append(p.trace, layer)
		status := 409
		switch {
		case p.target == "deny":
			if e, ok := err.(*route.Error); !ok || e.Status != 403 {
				t.Errorf("unexpected denial: %v", err)
			}
			status = 403
		case p.mode == "panic":
			if _, ok := err.(route.PanicError); !ok {
				t.Errorf("unexpected panic type %T", err)
			}
		default:
			if err != failure {
				t.Errorf("unexpected failure %v", err)
			}
		}
		return &route.Error{Status: status, Code: layer}
	})
}

type recorder struct {
	*httptest.ResponseRecorder
	headers, writes int
}

func (r *recorder) WriteHeader(status int)               { r.headers++; r.ResponseRecorder.WriteHeader(status) }
func (r *recorder) Write(data []byte) (int, error)       { r.writes++; return r.ResponseRecorder.Write(data) }
func (r *recorder) WriteString(data string) (int, error) { return r.Write([]byte(data)) }

func (p *probe) run(t *testing.T, level string, tc scenario) {
	r := route.Of("/probe", p.handle)
	r.Guards = []route.Guard{p}
	r.Interceptors = []route.Interceptor{p.intercept}
	r.Pipes = []route.PipeTransform{p}
	// Generated routes flatten class then method filters in declaration order.
	if level != "global" {
		r.Filters = append(r.Filters, p.filter(t, "class"))
	}
	if level == "method" {
		r.Filters = append(r.Filters, p.filter(t, "method"))
	}
	h, err := adapter.BuildWithMapper("", []route.Route{r}, nil, adapter.Middleware{
		Filters: []route.ExceptionFilter{p.filter(t, "global")},
		Global: gin.HandlersChain{func(c *gin.Context) {
			p.writer = c.Writer
			_ = p.step("middleware")
			c.Next()
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	w := &recorder{ResponseRecorder: httptest.NewRecorder()}
	h.ServeHTTP(w, httptest.NewRequest("GET", "/probe", nil))
	trace := strings.Join(p.trace, " ")
	body := w.Body.String()
	t.Logf("trace=%q status=%d body=%q headers=%d writes=%d", trace, w.Code, body, w.headers, w.writes)
	want, status, raw := tc.Trace, 409, `{"code":"`+level+`"}`
	switch tc.Name {
	case "ok":
		status, raw = 200, `{"code":"ok"}`
	case "middleware":
		status, raw = 500, `{"code":"INTERNAL"}`
	case "written":
		status, raw = 202, "first"
	default:
		want += " " + level
		if tc.Name == "deny" {
			status = 403
		}
	}
	if trace != want || w.Code != status || body != raw || w.headers != 1 || w.writes != 1 {
		t.Errorf("want trace=%q status=%d body=%q and one header/body write", want, status, raw)
	}
}
