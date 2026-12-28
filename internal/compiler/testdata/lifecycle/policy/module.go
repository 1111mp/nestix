package policy

import (
	app "github.com/1111mp/nestix"
	"shop.test/store/orders"
)

type Options struct{ Label orders.Label }

func interceptor(opts Options) orders.Label { return opts.Label }

func ForRoot(opts Options) app.Module {
	return app.Module{Providers: []any{app.Value(opts), app.GlobalInterceptor(interceptor)}}
}
