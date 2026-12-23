package shop

import (
	"github.com/1111mp/gin-app/prototype/a02/internal/catalog"
	"github.com/1111mp/gin-app/prototype/a02/internal/orders"
	"github.com/1111mp/gin-app/prototype/a02/internal/users"
	"github.com/1111mp/gin-app/prototype/a02/server"
	"go.uber.org/fx"
)

// Only the composition layer knows both sides of an interface conversion.
func Users() Module {
	return Module{"users", fx.Options(
		fx.Provide(users.NewModule, fx.Private),
		fx.Provide((*users.Module).Lookup),
		fx.Invoke(mount[*users.Module]),
	)}
}

func Catalog() Module {
	return Module{"catalog", fx.Options(
		fx.Provide(catalog.NewModule, fx.Private),
		fx.Invoke(mount[*catalog.Module]),
	)}
}

func Orders() Module {
	return Module{"orders", fx.Options(
		fx.Provide(
			orders.NewMemoryRepository,
			newOrderService,
			orders.NewModule,
			fx.Private,
		),
		fx.Invoke(mount[*orders.Module]),
	)}
}

func newOrderService(u users.Lookup, r orders.Repository) orders.Creator {
	return orders.NewService(u, r)
}

type registry []server.Module

func mount[T server.Module](r *registry, m T) { *r = append(*r, m) }
