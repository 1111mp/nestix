package users

import (
	"fmt"
	"sync/atomic"

	"github.com/1111mp/nestix"
)

type Lookup interface{ Get(string) string }
type Service struct{ calls atomic.Int64 }

func (s *Service) Get(id string) string {
	return fmt.Sprintf("user-%s-%d", id, s.calls.Add(1))
}

var Module = nestix.Module{
	Providers: []any{Service{}},
	Exports:   []any{nestix.Export[Lookup]()},
}
