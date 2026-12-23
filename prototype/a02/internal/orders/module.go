package orders

type Module struct{ h Controller }

func NewModule(svc Creator) *Module { return &Module{h: Controller{svc: svc}} }
