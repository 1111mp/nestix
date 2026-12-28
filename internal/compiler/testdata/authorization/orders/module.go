package orders

import (
	"context"
	"errors"
	"net/http"
	"slices"

	app "github.com/1111mp/nestix"
	"github.com/1111mp/nestix/route"
)

var roles = route.ListKey[string]("roles")
var denied = errors.New("forbidden")
var failure = errors.New("service failure")

func Policy() (*route.Reflector, error) {
	controller := route.Controller[Orders]()
	return route.NewReflector(
		roles.On(controller, []string{"admin"}),
		roles.On(controller.Handler("List"), []string{"staff"}),
		roles.On(controller.Handler("Public"), []string{}),
	)
}

type principal struct{}

type RoleGuard struct {
	Policy *route.Reflector `inject:""`
}

func (guard *RoleGuard) CanActivate(ctx context.Context, headers http.Header) (context.Context, error) {
	execution, ok := route.ExecutionFrom(ctx)
	if !ok || !execution.HasHandler() {
		return nil, denied
	}
	if execution.Type() != "http" || execution.Controller() != route.Controller[Orders]() {
		return nil, errors.New("missing execution")
	}
	request := execution.Request()
	if request.Pattern != execution.Pattern() || request.URL.Path != execution.Pattern() || request.Method != "GET" || request.Header.Get("X-ID") != headers.Get("X-ID") {
		return nil, errors.New("wrong request")
	}
	allowed, defined := roles.GetAllAndOverride(guard.Policy, execution.Handler(), execution.Controller())
	if !defined || len(allowed) > 0 && !slices.Contains(allowed, headers.Get("X-Role")) {
		return nil, denied
	}
	if len(allowed) > 0 {
		allowed[0] = "mutated"
	}
	return context.WithValue(ctx, principal{}, headers.Get("X-ID")), nil
}

func Check(ctx context.Context) string {
	execution, ok := route.ExecutionFrom(ctx)
	if !ok || execution.Handler().Type != route.Controller[Orders]().Type {
		return "missing execution"
	}
	request := execution.Request()
	identifier := request.Header.Get("X-ID")
	if identifier == "" || ctx.Value(principal{}) != identifier || request.Context().Value(principal{}) != identifier {
		return "wrong principal"
	}
	return execution.Handler().Method + ":" + identifier
}

type Filter struct{}

func (*Filter) Catch(ctx context.Context, err error) (*route.Error, bool) {
	execution, ok := route.ExecutionFrom(ctx)
	if ok && !execution.HasHandler() && err == denied {
		return &route.Error{Status: 403, Code: "MISSING_TARGET"}, true
	}
	if !ok || execution.Controller() != route.Controller[Orders]() {
		return nil, false
	}
	if err == denied && ctx.Value(principal{}) == nil {
		return &route.Error{Status: 403, Code: execution.Handler().Method}, true
	}
	if err == failure {
		return &route.Error{Status: 409, Code: Check(ctx)}, true
	}
	if _, ok := err.(route.PanicError); ok {
		return &route.Error{Status: 500, Code: Check(ctx)}, true
	}
	return nil, false
}

// @Controller /orders
// @UseGuards RoleGuard
// @UseFilters Filter
type Orders struct{}

// @GET /list
func (*Orders) List(ctx context.Context, input struct{}) (string, error) { return Check(ctx), nil }

// @GET /public
func (*Orders) Public(ctx context.Context, input struct{}) (string, error) { return Check(ctx), nil }

// @GET /admin
func (*Orders) Admin(ctx context.Context, input struct{}) (string, error) { return Check(ctx), nil }

// @GET /fail
func (*Orders) Fail(context.Context, struct{}) (string, error) { return "", failure }

// @GET /panic
func (*Orders) Panic(context.Context, struct{}) (string, error) { panic("private") }

var Module = app.Module{Providers: []any{Policy}, Controllers: []any{Orders{}}}
