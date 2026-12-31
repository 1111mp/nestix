package gin

import (
	"net/http/httptest"
	"reflect"
	"strconv"
	"testing"

	"github.com/gin-gonic/gin"
)

func BenchmarkDTOBinding(b *testing.B) {
	type input struct {
		ID string `uri:"id"`
		Q  string `query:"q"`
	}
	var in input
	dst := reflect.ValueOf(&in).Elem()
	b.Run("Assign", func(b *testing.B) {
		for b.Loop() {
			dst.Field(0).SetString("42")
			dst.Field(1).SetString("x")
		}
	})
	for _, raw := range []string{"q=x", "q=x&q=y", "q=a%2Fb", "q=x&other=y"} {
		c := &gin.Context{Request: httptest.NewRequest("GET", "/?"+raw, nil), Params: gin.Params{{Key: "id", Value: "42"}}}
		var p fieldPlan
		b.Run(raw, func(b *testing.B) {
			for b.Loop() {
				if err := p.bind(c, &in); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
	type paths struct{ A, B, C, D, E, F, G, H string }
	var v paths
	for _, n := range []int{0, 1, 4, 8} {
		c := &gin.Context{}
		for i := range n {
			c.Params = append(c.Params, gin.Param{Key: string(rune('A' + i)), Value: "42"})
		}
		var p fieldPlan
		b.Run("Paths"+strconv.Itoa(n), func(b *testing.B) {
			for b.Loop() {
				if err := p.bind(c, &v); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
