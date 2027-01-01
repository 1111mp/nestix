package gin

import (
	"net/http/httptest"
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
	for _, raw := range []string{"q=x", "q=x&q=y", "q=a%2Fb", "q=x&other=y"} {
		c := &gin.Context{Request: httptest.NewRequest("GET", "/?"+raw, nil), Params: gin.Params{{Key: "id", Value: "42"}}}
		var p fieldPlan
		b.Run(raw, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if err := p.bind(c, &in); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
	type paths struct {
		A string `uri:"A"`
		B string `uri:"B"`
		C string `uri:"C"`
		D string `uri:"D"`
		E string `uri:"E"`
		F string `uri:"F"`
		G string `uri:"G"`
		H string `uri:"H"`
	}
	var v paths
	for _, n := range []int{0, 1, 4, 8} {
		c := &gin.Context{}
		for i := range n {
			c.Params = append(c.Params, gin.Param{Key: string(rune('A' + i)), Value: "42"})
		}
		var p fieldPlan
		b.Run("Paths"+strconv.Itoa(n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if err := p.bind(c, &v); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
