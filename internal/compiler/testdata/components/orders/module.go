package orders

import (
	"context"
	"errors"
	"net/http"
	"strings"

	app "github.com/1111mp/nestix"
	"github.com/1111mp/nestix/route"
)

// @Decorator Restricted
var Restricted = route.ScalarKey[bool]("restricted")

type TraceKey struct{}
type principal struct{}
type accepted struct{}

// One trace per request, owned by the middleware.
type Trace struct {
	ID, Method, Scenario string
	Parent               context.Context
	Cancel               context.CancelFunc
	Events               []string
	Errorf               func(string, ...any)
	reflector            *route.Reflector
}

func Record(ctx context.Context, stage string) *Trace {
	tr := ctx.Value(TraceKey{}).(*Trace)
	tr.Events = append(tr.Events, stage)
	// A panic alone could be mistaken for an expected application panic.
	fail := func(reason string) {
		tr.Errorf("%s at %s: %s", tr.ID, stage, reason)
		panic(reason)
	}
	ex, ok := route.ExecutionFrom(ctx)
	target := route.Controller[Orders]()
	if !ok || !ex.HasHandler() || ex.Type() != "http" || ex.Controller() != target || ex.Handler() != target.Handler(tr.Method) || ex.Reflector() == nil {
		fail("wrong execution target")
	}
	if stage == "identity" {
		tr.reflector = ex.Reflector()
	}
	restricted, defined := Restricted.GetAllAndOverride(ex.Reflector(), ex.Handler(), ex.Controller())
	if !defined || restricted != (tr.Method == "Admin") || tr.reflector != ex.Reflector() {
		fail("wrong metadata")
	}
	req := ex.Request()
	if req.Header.Get("X-ID") != tr.ID || req.URL.Path != "/orders/"+strings.ToLower(tr.Method) || req.Pattern != req.URL.Path || req.Body != http.NoBody || req.Context() != ctx {
		fail("wrong snapshot")
	}
	req.Header.Set("X-ID", "changed")
	req.URL.Path = "/changed"
	deadline, has := ctx.Deadline()
	want, _ := tr.Parent.Deadline()
	if !has || !deadline.Equal(want) || ctx.Done() != tr.Parent.Done() || ctx.Err() != tr.Parent.Err() {
		fail("lost parent context")
	}
	var wantPrincipal any
	if stage != "identity" && tr.Scenario != "identity-deny" && tr.Scenario != "identity-panic" {
		wantPrincipal = tr.ID
	}
	if ctx.Value(principal{}) != wantPrincipal {
		fail("lost identity")
	}
	passed := wantPrincipal != nil && stage != "policy" && tr.Scenario != "deny" && tr.Scenario != "guard-panic"
	if (ctx.Value(accepted{}) != nil) != passed {
		fail("wrong guard context")
	}
	return tr
}

type Identity struct{}

func (*Identity) CanActivate(ctx context.Context, h http.Header) (context.Context, error) {
	tr := Record(ctx, "identity")
	child := context.WithValue(ctx, principal{}, h.Get("X-ID"))
	switch tr.Scenario {
	case "identity-deny":
		return child, denied
	case "identity-panic":
		panic("private")
	case "cancel":
		tr.Cancel()
	}
	return child, nil
}

var denied = errors.New("denied")
var failure = errors.New("failure")

type Policy struct{}

func (*Policy) CanActivate(ctx context.Context, _ http.Header) (context.Context, error) {
	tr := Record(ctx, "policy")
	child := context.WithValue(ctx, accepted{}, true)
	switch tr.Scenario {
	case "deny":
		return child, denied // An unsuccessful guard cannot commit its child.
	case "guard-panic":
		panic("private")
	}
	return child, nil
}

type Around struct{}

func (*Around) Intercept(ctx context.Context, next route.Next) (any, error) {
	tr := Record(ctx, "in")
	defer Record(ctx, "out")
	switch tr.Scenario {
	case "short":
		return tr.ID, nil
	case "reject":
		return nil, denied
	case "interceptor-panic":
		panic("private")
	}
	return next()
}

type Local struct{}

func (*Local) Catch(ctx context.Context, err error) (*route.Error, bool) {
	Record(ctx, "local")
	return &route.Error{Status: 403, Code: "DENIED"}, err == denied
}

type Fallback struct{}

func (*Fallback) Catch(ctx context.Context, err error) (*route.Error, bool) {
	Record(ctx, "global")
	switch err {
	case failure:
		return &route.Error{Status: 409, Code: "FAILED"}, true
	case context.Canceled:
		return &route.Error{Status: 408, Code: "CANCELED"}, true
	case context.DeadlineExceeded:
		return &route.Error{Status: 408, Code: "TIMEOUT"}, true
	case route.PanicError{}:
		return &route.Error{Status: 500, Code: "PANIC"}, true
	}
	return nil, false
}

// @Controller /orders
// @Restricted true
// @UseGuards Policy
// @UseInterceptors Around
// @UseFilters Local
type Orders struct{}

// @GET /admin
func (*Orders) Admin(ctx context.Context, _ struct{}) (string, error) { return handle(ctx) }

// @GET /public
// @Restricted false
func (*Orders) Public(ctx context.Context, _ struct{}) (string, error) { return handle(ctx) }

func handle(ctx context.Context) (string, error) {
	tr := Record(ctx, "handler")
	switch tr.Scenario {
	case "panic":
		panic("private")
	case "fail":
		return "", failure
	}
	return tr.ID, ctx.Err()
}

var Module = app.Module{Providers: []any{app.GlobalGuard(Identity{}), app.GlobalFilter(Fallback{})}, Controllers: []any{Orders{}}}
