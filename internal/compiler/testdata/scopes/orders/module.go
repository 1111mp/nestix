package orders

import (
	"context"
	"errors"
	"fmt"
	app "github.com/1111mp/nestix"
	"github.com/1111mp/nestix/route"
	"net/http"
	"sync/atomic"
	"weak"
)

var Requests, Controllers, Logs, Singles atomic.Int64
var Failure = errors.New("private constructor detail")

type Local struct {
	ID      string
	Payload [8192]byte
}
type Log struct{ N int64 }

func NewLog() *Log { return &Log{Logs.Add(1)} }

type Single struct{ Log *Log }

func NewSingle(l *Log) *Single { Singles.Add(1); return &Single{l} }

type Probe struct {
	Value   weak.Pointer[Local]
	Context context.Context
}

var Saved = make(chan Probe, 8)

func NewLocal(ctx context.Context) (*Local, error) {
	Requests.Add(1)
	ex, _ := route.ExecutionFrom(ctx)
	id := ex.Request().Header.Get("ID")
	v := &Local{ID: id}
	switch id {
	case "error", "panic", "deny", "ok", "factory":
		Saved <- Probe{weak.Make(v), ctx}
	}
	if id == "factory" {
		return nil, Failure
	}
	return v, nil
}

type Guard struct {
	Local *Local `inject:""`
}

func (g *Guard) CanActivate(ctx context.Context, h http.Header) (context.Context, error) {
	if g.Local.ID != h.Get("ID") {
		panic("wrong request")
	}
	if g.Local.ID == "deny" {
		return ctx, &route.Error{Status: 403, Code: "DENIED"}
	}
	g.Local.Payload[0] = 1
	return ctx, nil
}

type Service struct {
	Local *Local `inject:""`
	Log   *Log   `inject:""`
}
type Filter struct{}

func (*Filter) Catch(ctx context.Context, err error) (*route.Error, bool) {
	if errors.Is(err, Failure) {
		return &route.Error{Status: 503, Code: "FAILED"}, true
	}
	if _, ok := errors.AsType[route.PanicError](err); ok {
		return &route.Error{Status: 500, Code: "PANIC"}, true
	}
	return nil, false
}

// @Controller /scope
// @UseGuards Guard
// @UseFilters Filter
type Controller struct {
	Service *Service
	Single  *Single
	Log     *Log
}

func NewController(s *Service, a *Single, l, l2 *Log, v *Local) *Controller {
	Controllers.Add(1)
	if l != l2 || l == a.Log || l == s.Log || s.Log == a.Log || s.Local != v || v.Payload[0] != 1 {
		panic("bad scope")
	}
	return &Controller{s, a, l}
}

// @GET /probe
func (c *Controller) Get(ctx context.Context, _ struct{}) (string, error) {
	id := c.Service.Local.ID
	if id == "panic" {
		panic("private")
	}
	if id == "error" {
		return "", &route.Error{Status: 409, Code: "CONFLICT"}
	}
	return fmt.Sprintf("%s/%d", id, c.Single.Log.N), nil
}

var Module = app.Module{Providers: []any{app.RequestScoped(NewLocal), app.Transient(NewLog), NewSingle, Service{}}, Controllers: []any{NewController}}
