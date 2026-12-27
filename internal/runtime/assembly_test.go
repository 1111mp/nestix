package runtime

import (
	"testing"

	"github.com/1111mp/nestix/route"
	"go.uber.org/fx"
)

type first interface{ First() }
type second interface{ Second() }
type shared struct{ id int }

func (*shared) First()  {}
func (*shared) Second() {}

func TestAssembly(t *testing.T) {
	count := 0
	newService := func() *shared { count++; return &shared{count} }
	var got []*shared
	nodes := []Node{
		{New: newService},
		{New: newService},
		{New: func(a *shared, b first, c second, d first, e *shared) int {
			got = append(got, a, b.(*shared), c.(*shared), d.(*shared), e)
			return 1
		}, Inputs: []int{0, 0, 0, 0, 1}},
	}
	for i := 1; i <= 2; i++ {
		opt, err := Assembly(nodes, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := fx.New(fx.NopLogger, opt).Err(); err != nil {
			t.Fatal(err)
		}
		if count != i*2 || len(got) != 5 || got[0] != got[1] || got[0] != got[2] || got[0] != got[3] || got[0] == got[4] || got[0].id != i*2-1 {
			t.Fatalf("count %d, instances %v", count, got)
		}
		got = nil
	}
}

func TestInvalidAssembly(t *testing.T) {
	for _, nodes := range [][]Node{
		{{New: func(int) int { return 0 }, Inputs: []int{0}}},
		{{New: 123}},
		{{New: func() {}}},
		{{New: func() (int, bool) { return 0, false }}},
		{{New: func() (int, int, error) { return 0, 0, nil }}},
		{{New: func() (int, error) { return 0, nil }, Routes: func(any) []route.Route { return nil }}},
		{{New: func() int { return 0 }}, {New: func(first) int { return 0 }, Inputs: []int{0}}},
	} {
		if _, err := Assembly(nodes, nil, nil); err == nil {
			t.Fatal("accepted invalid node")
		}
	}
}
