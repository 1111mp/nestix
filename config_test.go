package nestix

import (
	"errors"
	"net"
	"os"
	"slices"
	"testing"

	"github.com/1111mp/nestix/appconfig"
)

func TestParallelConfig(t *testing.T) {
	type settings struct {
		Name string `env:"NAME" validate:"required"`
		Zone string `env:"ZONE" validate:"required"`
	}
	before := os.Environ()
	old := assembly
	defer func() { assembly = old }()
	seen := make(chan settings, 2)
	assembly = []NodeV1{{New: func(fn appconfig.Lookup) (*settings, error) { return appconfig.Load[settings](fn) }},
		{New: func(s *settings) int { seen <- *s; return 1 }, Inputs: []int{0}}}
	entered := make(chan struct{}, 2)
	release := make(chan struct{})
	errs := make(chan error, 2)
	for _, name := range []string{"one", "two"} {
		a := New(Module{})
		a.SetConfigLookup(func(key string) (string, bool) {
			if key == "NAME" {
				entered <- struct{}{}
				<-release
			}
			return name + key, true
		})
		go func() { errs <- a.Listen("invalid") }()
	}
	for range 2 {
		select {
		case <-entered:
		case err := <-errs:
			close(release)
			t.Fatalf("early failure: %v", err)
		}
	}
	close(release)
	want := map[settings]bool{{"oneNAME", "oneZONE"}: true, {"twoNAME", "twoZONE"}: true}
	for range 2 {
		var addr *net.AddrError
		if err := <-errs; !errors.As(err, &addr) {
			t.Fatal(err)
		}
		delete(want, <-seen)
	}
	if len(want) != 0 || !slices.Equal(before, os.Environ()) {
		t.Fatal("app settings crossed or environment changed")
	}
}
