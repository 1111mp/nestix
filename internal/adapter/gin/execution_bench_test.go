package gin

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/1111mp/nestix/route"
)

type executionBenchGuard int

func (reads executionBenchGuard) CanActivate(ctx context.Context, _ http.Header) (context.Context, error) {
	if reads < 0 {
		return ctx, nil
	}
	ex, ok := route.ExecutionFrom(ctx)
	if !ok || ex.Pattern() != "/orders/:id" {
		return ctx, errors.New("missing execution metadata")
	}
	for i := 0; i < int(reads); i++ {
		r := ex.Request()
		if r.Header.Get("Authorization") != "Bearer example" || r.URL.Path != "/orders/42" {
			return ctx, errors.New("invalid snapshot")
		}
	}
	return ctx, nil
}

func BenchmarkExecutionHTTP(b *testing.B) {
	for _, tc := range []struct {
		name  string
		reads executionBenchGuard
	}{{"Unread", -1}, {"Metadata", 0}, {"Request3", 3}} {
		b.Run(tc.name, func(b *testing.B) {
			endpoint := route.Of("/orders/:id", func(context.Context, struct{}) (string, error) { return "ok", nil })
			endpoint.Guards = []route.Guard{tc.reads}
			h, err := Build("", []route.Route{endpoint})
			if err != nil {
				b.Fatal(err)
			}
			req := httptest.NewRequest("GET", "/orders/42?expand=items", nil)
			req.Header = http.Header{
				"Authorization": {"Bearer example"}, "Accept": {"application/json"}, "User-Agent": {"orders-client/1.0"},
				"Accept-Encoding": {"gzip, br"}, "X-Request-Id": {"request-42"}, "X-Forwarded-For": {"192.0.2.1"},
				"Accept-Language": {"zh-CN,en;q=0.8"}, "Cookie": {"session=example", "theme=dark"},
			}
			b.ReportAllocs()
			for b.Loop() {
				w := httptest.NewRecorder()
				h.ServeHTTP(w, req)
				if w.Code != 200 {
					b.Fatal(w.Code, w.Body)
				}
			}
		})
	}
}
