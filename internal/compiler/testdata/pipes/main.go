package main

import (
	"context"

	app "github.com/1111mp/nestix"
	"github.com/1111mp/nestix/route"
	"shop.test/store/orders"
)

type Config struct{ Prefix string }

func NewConfig() *Config { return &Config{"global"} }

type Global struct {
	Config *Config `inject:""`
}

func (g *Global) Transform(_ context.Context, _ any, _ route.ArgumentMetadata) error {
	orders.Record(g.Config.Prefix)
	return nil
}

var Root = app.Module{Providers: []any{NewConfig, app.GlobalPipe(Global{})}, Imports: []app.Module{orders.Module}}

func main() { app.New(Root) }
