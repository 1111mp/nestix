package orders

import (
	"context"
	"errors"
	"net/http"
	"os"
	"slices"

	app "github.com/1111mp/nestix"
	"github.com/1111mp/nestix/route"
	"shop.test/store/policy"
)

// @Decorator Public
var Anonymous = route.ScalarKey[bool]("access.public")

var denied = errors.New("denied")

var Audit = route.ScalarKey[bool]("audit")

func Policy() (*route.Reflector, error) {
	target := route.Controller[OrdersController]()
	if os.Getenv("CONFLICT") == "yes" {
		return route.NewReflector(Anonymous.On(target, true))
	}
	return route.NewReflector(Audit.On(target, true))
}

type Guard struct {
	Policy *route.Reflector `inject:""`
}

func (g *Guard) CanActivate(ctx context.Context, headers http.Header) (context.Context, error) {
	ex, ok := route.ExecutionFrom(ctx)
	if !ok || !ex.HasHandler() || ex.Reflector() == nil {
		return nil, denied
	}
	if audit, ok := Audit.Get(g.Policy, route.Controller[OrdersController]()); !ok || !audit || g.Policy != ex.Reflector() {
		return nil, errors.New("DI mismatch")
	}
	public, _ := Anonymous.GetAllAndOverride(ex.Reflector(), ex.Handler(), ex.Controller())
	if public {
		return ctx, nil
	}
	roles, defined := policy.AllowedRoles.GetAllAndOverride(ex.Reflector(), ex.Handler(), ex.Controller())
	if !defined || !slices.Contains(roles, headers.Get("X-Role")) {
		return nil, denied
	}
	return ctx, nil
}

type Filter struct{}

func (*Filter) Catch(_ context.Context, err error) (*route.Error, bool) {
	return &route.Error{Status: 403, Code: "DENIED"}, err == denied
}

// OrdersController illustrates a mention of @Public in prose, e.g. user@example.com.
// @Controller /orders
// @Roles admin
// @Public false
type OrdersController struct{}

// Admin inherits the controller policy.
// @GET /admin
func (*OrdersController) Admin(context.Context, struct{}) (string, error) { return "admin", nil }

// List permits a narrower set of roles.
// @GET /list
// @Roles staff, manager
func (*OrdersController) List(context.Context, struct{}) (string, error) { return "list", nil }

/*
 * Public allows anonymous reads.
 * @GET /public
 * @Public
 */
func (*OrdersController) Public(context.Context, struct{}) (string, error) { return "public", nil }

var Module = app.Module{Providers: []any{Policy, app.GlobalGuard(Guard{}), app.GlobalFilter(Filter{})}, Controllers: []any{OrdersController{}}}
