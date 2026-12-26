package names

import "github.com/1111mp/nestix"

// @Discover
var Module = nestix.Module{Exports: []any{nestix.Export[Formatter]()}}

type Formatter interface{ Format(string) string }

// @Provider
type Service struct{}

func (*Service) Format(name string) string { return "Dr. " + name }
