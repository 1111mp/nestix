package users

type Module struct{ h Controller }

func NewModule() *Module { return &Module{h: Controller{svc: &service{}}} }
