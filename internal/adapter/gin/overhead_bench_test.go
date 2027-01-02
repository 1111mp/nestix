package gin

import (
	"context"
	"net/http"
	"reflect"
	"testing"

	"github.com/1111mp/nestix/route"
	g "github.com/gin-gonic/gin"
)

// Keep results observable across indirect calls, as they are in the adapter.
var overheadContext context.Context
var overheadOutput any
var overheadHeader string

func newResponseBenchmarkHandler(kind string) http.Handler {
	h := g.New()
	var out any = "ok"
	h.GET("/probe", func(c *g.Context) {
		if kind == "NativeJSON" {
			c.JSON(http.StatusOK, out)
			return
		}
		writeSuccess(c, route.Response{}, out, nil)
	})
	return h
}

// BenchmarkFrameworkOverhead isolates request costs without body parsing or Pipes.
// Requests and DTOs are prepared outside the timed loop.
func BenchmarkFrameworkOverhead(b *testing.B) {
	for _, scenario := range []string{"Simple", "Unread"} {
		req := comparisonRequest(scenario)
		r := route.Of("/probe", func(context.Context, struct{}) (string, error) { return "ok", nil })
		b.Run("Context/"+scenario, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				overheadContext = r.RequestContext(req, "/probe")
			}
		})
		ctx := r.RequestContext(req, "/probe")
		ex, _ := route.ExecutionFrom(ctx)
		b.Run("RequestRead/"+scenario, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				overheadHeader = ex.Request().Header.Get("Accept")
			}
		})
	}

	r := route.Of("/probe", func(context.Context, struct{}) (string, error) { return "ok", nil })
	in := r.NewInput()
	ctx := context.Background()
	b.Run("InvokeString", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			var err error
			overheadOutput, err = r.Invoke(ctx, in)
			if err != nil {
				b.Fatal(err)
			}
		}
	})
	for _, tc := range []struct {
		name string
		in   any
	}{
		{"Empty", &struct{}{}},
		{"Strings", &comparisonInput{ID: "42", Expand: "items"}},
		{"Required", &struct {
			ID string `binding:"required"`
		}{ID: "42"}},
	} {
		var plan fieldPlan
		plan.prepare(reflect.TypeOf(tc.in).Elem())
		v := new(inputValidator)
		if err := v.validate(tc.in, plan.hasValidation); err != nil {
			b.Fatal(err)
		}
		b.Run("Validate/"+tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if err := v.validate(tc.in, plan.hasValidation); err != nil {
					b.Fatal(err)
				}
			}
		})
	}

	// Same response bytes and content type; Data also sets Content-Length.
	for _, kind := range []string{"NativeJSON", "Framework"} {
		h := newResponseBenchmarkHandler(kind)
		req := comparisonRequest("Simple")
		w := &discardResponse{header: make(http.Header)}
		h.ServeHTTP(w, req)
		b.Run("Response/"+kind, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				clear(w.header)
				h.ServeHTTP(w, req)
			}
		})
	}
}
