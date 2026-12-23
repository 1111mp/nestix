package users

import "context"

type Module struct{ h Controller }

func NewModule() *Module { return &Module{h: Controller{svc: &service{}}} }

type Lookup interface {
	Exists(context.Context, string) (bool, error)
}

func (m *Module) Lookup() Lookup { return m.h.svc }
