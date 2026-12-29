package gin

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/1111mp/nestix/route"
)

func BenchmarkSingletonHTTP(b *testing.B) {
	h, err := Build("", []route.Route{route.Of("/probe", func(context.Context, struct{}) (string, error) { return "ok", nil })})
	if err != nil {
		b.Fatal(err)
	}
	req := httptest.NewRequest("GET", "/probe", nil)
	b.ReportAllocs()
	for b.Loop() {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != 200 {
			b.Fatal(w.Code)
		}
	}
}
