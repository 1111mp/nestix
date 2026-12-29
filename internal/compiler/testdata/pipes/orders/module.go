package orders

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"sync"

	app "github.com/1111mp/nestix"
	"github.com/1111mp/nestix/route"
)

var mu sync.Mutex
var events []string

func Record(s string) { mu.Lock(); defer mu.Unlock(); events = append(events, s) }
func Drain() string {
	mu.Lock()
	defer mu.Unlock()
	s := strings.Join(events, " ")
	events = nil
	return s
}

type key struct{}
type Guard struct{}

func (*Guard) CanActivate(ctx context.Context, h http.Header) (context.Context, error) {
	Record("guard")
	s := h.Get("Scenario")
	if s == "deny" {
		return nil, &route.Error{Status: 403, Code: "DENIED"}
	}
	return context.WithValue(ctx, key{}, s), nil
}

type Around struct{}

func (*Around) Intercept(ctx context.Context, next route.Next) (any, error) {
	Record("enter")
	if ctx.Value(key{}) == "short" {
		Record("short")
		return "cache", nil
	}
	out, err := next()
	if err != nil {
		Record("error")
	} else {
		Record("exit")
	}
	return out, err
}

type Filter struct{}

func (*Filter) Catch(ctx context.Context, err error) (*route.Error, bool) {
	Record("filter")
	if _, ok := errors.AsType[route.PanicError](err); ok {
		return &route.Error{Status: 500, Code: "RECOVERED"}, true
	}
	if public, ok := errors.AsType[*route.Error](err); ok {
		return public, true
	}
	return nil, false
}

type Input struct {
	Raw   string `uri:"id" json:"-"`
	ID    int    `json:"-" uri:"-" binding:"gt=0"`
	Count int    `query:"count" json:"-" binding:"gt=0"`
	Name  string `json:"name" binding:"required"`
}
type Limit struct{ Max int }

func NewLimit() *Limit { return &Limit{100} }

type Parse struct {
	Limit *Limit `inject:""`
}

func (p *Parse) Transform(ctx context.Context, v any, m route.ArgumentMetadata) error {
	Record("parse")
	ex, ok := route.ExecutionFrom(ctx)
	if !ok || !ex.HasHandler() || m.Metatype != reflect.TypeOf(v).Elem() {
		return errors.New("invalid metadata")
	}
	if ex.Handler().Method == "Other" {
		return nil
	}
	in := v.(*Input)
	id, err := strconv.Atoi(in.Raw)
	if err != nil || id > p.Limit.Max {
		return &route.Error{Status: 400, Code: "BAD_ID"}
	}
	in.ID = id
	return nil
}

type Trim struct{}

func (*Trim) Transform(ctx context.Context, v any, _ route.ArgumentMetadata) error {
	Record("trim")
	in := v.(*Input)
	in.Name = strings.TrimSpace(in.Name)
	switch ctx.Value(key{}) {
	case "panic":
		panic("private")
	case "private":
		return errors.New("private")
	case "reject":
		return &route.Error{Status: 422, Code: "REJECTED"}
	}
	return nil
}

type Upper struct{}

func (*Upper) Transform(_ context.Context, v any, _ route.ArgumentMetadata) error {
	Record("upper")
	in := v.(*Input)
	if in.Name != strings.TrimSpace(in.Name) {
		return errors.New("wrong order")
	}
	in.Name = strings.ToUpper(in.Name)
	return nil
}

// @Controller /orders
// @UseGuards Guard
// @UseInterceptors Around
// @UsePipes Parse
// @UseFilters Filter
type Orders struct{}

// @POST /:id
// @UsePipes Trim, Upper
func (*Orders) Create(_ context.Context, in Input) (string, error) {
	Record("controller")
	return fmt.Sprintf("%d/%d/%s", in.ID, in.Count, in.Name), nil
}

type Simple struct {
	ID int `uri:"id" binding:"gt=0"`
}

// @GET /:id
func (*Orders) Other(_ context.Context, in Simple) (int, error) {
	Record("other")
	return in.ID, nil
}

var Module = app.Module{Providers: []any{NewLimit}, Controllers: []any{Orders{}}}
