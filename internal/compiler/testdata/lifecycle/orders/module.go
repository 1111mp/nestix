package orders

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	app "github.com/1111mp/nestix"
	"github.com/1111mp/nestix/route"
)

// Requests in this fixture run serially so even the JSON decoder can record its position.
var Trace []string

func Record(event string) { Trace = append(Trace, event) }

type Key struct{}
type Guard struct{}

func (*Guard) CanActivate(ctx context.Context, h http.Header) (context.Context, error) {
	Record("guard")
	if h.Get("Scenario") == "deny" {
		return nil, &route.Error{Status: 403, Code: "DENIED"}
	}
	return context.WithValue(ctx, Key{}, h.Get("Scenario")), nil
}

type Input struct {
	Name string `json:"name" binding:"required"`
}

func (i *Input) UnmarshalJSON(data []byte) error {
	Record("bind")
	type plain Input
	return json.Unmarshal(data, (*plain)(i))
}

var Failure = errors.New("private")

type Local struct{}

func (*Local) Catch(ctx context.Context, err error) (*route.Error, bool) {
	Record("local")
	if public, ok := errors.AsType[*route.Error](err); ok {
		return public, true
	}
	if ctx.Value(Key{}) == "fail" && errors.Is(err, Failure) {
		return &route.Error{Status: 409, Code: "CONFLICT"}, true
	}
	return nil, false
}

type Label string

func (l Label) Intercept(_ context.Context, next route.Next) (any, error) {
	Record(string(l))
	out, err := next()
	Record(string(l) + "-out")
	return out, err
}

type Settings struct{ Label Label }

func NewSettings() *Settings { return &Settings{Label: "class"} }

type Class struct {
	Settings *Settings `inject:""`
}

func (c *Class) Intercept(ctx context.Context, next route.Next) (any, error) {
	return c.Settings.Label.Intercept(ctx, next)
}

type Method struct{}

func (*Method) Intercept(ctx context.Context, next route.Next) (any, error) {
	switch ctx.Value(Key{}) {
	case "short":
		Record("short")
		return "cached", nil
	case "reject":
		Record("reject")
		return nil, &route.Error{Status: 409, Code: "REJECTED"}
	}
	return Label("method").Intercept(ctx, next)
}

// @Controller /orders
// @UseInterceptors Class
// @UseGuards Guard
type Orders struct{}

// @POST /create
// @UseFilters Local
// @UseInterceptors Method
func (*Orders) Create(ctx context.Context, in Input) (string, error) {
	Record("controller")
	switch ctx.Value(Key{}) {
	case "ok":
		return in.Name, nil
	case "default":
		return "", errors.New("unmapped private error")
	case "panic":
		panic("private")
	default:
		return "", Failure
	}
}

// @POST /repeat
// @UseFilters Local
// @UseInterceptors Method
func (o *Orders) Repeat(ctx context.Context, in Input) (string, error) {
	return o.Create(ctx, in)
}

var Module = app.Module{Providers: []any{NewSettings}, Controllers: []any{Orders{}}}

// @GET /list
func (*Orders) List(context.Context, struct{}) (string, error) {
	Record("list")
	return "listed", nil
}
