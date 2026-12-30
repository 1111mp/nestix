package main

import (
	"context"
	"errors"
	"log"
	"os"

	"example.com/t56/orders"
	"example.com/t56/products"
	"example.com/t56/settings"
	"github.com/1111mp/nestix"
	"github.com/1111mp/nestix/appconfig"
	"github.com/1111mp/nestix/route"
)

type Filter struct{}

func (*Filter) Catch(_ context.Context, err error) (*route.Error, bool) {
	if errors.Is(err, products.ErrSoldOut) {
		return &route.Error{Status: 409, Code: "OUT_OF_STOCK"}, true
	}
	if _, ok := errors.AsType[*route.Error](err); ok {
		return nil, false
	}
	return &route.Error{Status: 500, Code: "ORDER_FAILED"}, true
}

var AppModule = nestix.Module{
	Imports:   []nestix.Module{appconfig.ForRoot[settings.Config](), orders.Module},
	Providers: []any{nestix.GlobalFilter(Filter{})},
}

func main() {
	if err := nestix.New(AppModule).Listen("127.0.0.1:" + os.Getenv("ORDERS_PORT")); err != nil {
		log.Fatal(err)
	}
}
