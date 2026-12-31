package nestix

import (
	"github.com/1111mp/nestix/internal/runtime"
	"github.com/1111mp/nestix/route"
	"go.uber.org/fx"
	"net/http"
)

// Only copied into disposable benchmark trees. Assemble via Fx up to the
// same handler factory used by Listen, without opening a TCP listener.
func (a *App) BenchmarkHandler() (http.Handler, error) {
	var routes []route.Route
	opts, err := runtime.Assembly(assembly, &routes, a.lookup, &a.middleware.Guards, &a.middleware.Filters, &a.middleware.Interceptors)
	if err != nil {
		return nil, err
	}
	if err := fx.New(opts, fx.NopLogger).Err(); err != nil {
		return nil, err
	}
	return a.handler(routes)
}
