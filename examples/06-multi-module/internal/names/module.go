package names

import "github.com/1111mp/gin-app"

// @Discover
var Module = ginapp.Module{Exports: []any{ginapp.Export[Formatter]()}}

type Formatter interface{ Format(string) string }

// @Provider
type Service struct{}

func (*Service) Format(name string) string { return "Dr. " + name }
