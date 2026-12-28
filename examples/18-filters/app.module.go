package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/1111mp/nestix"
	"github.com/1111mp/nestix/route"
)

type Conflict struct{ Kind string }

func (*Conflict) Error() string { return "private order details" }

type Policy struct{ Status int }

func NewPolicy() *Policy { return &Policy{Status: 409} }

type MethodFilter struct {
	Policy *Policy `inject:""`
}

func (f *MethodFilter) Catch(_ context.Context, err error) (*route.Error, bool) {
	if e, ok := errors.AsType[*Conflict](err); ok && e.Kind == "duplicate" {
		return &route.Error{Status: f.Policy.Status, Code: "DUPLICATE"}, true
	}
	return nil, false
}

type OrderFilter struct{}

func (*OrderFilter) Catch(_ context.Context, err error) (*route.Error, bool) {
	if e, ok := errors.AsType[*Conflict](err); ok && (e.Kind == "duplicate" || e.Kind == "locked") {
		return &route.Error{Status: 409, Code: "ORDER_LOCKED"}, true
	}
	return nil, false
}

func NewGlobalFilter(p *Policy) route.ExceptionFilter {
	return route.Catch[*Conflict](func(context.Context, *Conflict) *route.Error {
		return &route.Error{Status: p.Status, Code: "CONFLICT"}
	})
}

// @Controller /orders
// @UseFilters OrderFilter
type Orders struct{}
type Input struct {
	Kind string `uri:"kind"`
}

// @GET /:kind
// @UseFilters MethodFilter
func (*Orders) Get(_ context.Context, in Input) (string, error) {
	switch in.Kind {
	case "ok":
		return "ok", nil
	case "unknown":
		return "", errors.New("private storage details")
	case "panic":
		panic("private panic")
	}
	return "", fmt.Errorf("save: %w", &Conflict{Kind: in.Kind})
}

var AppModule = nestix.Module{
	Controllers: []any{Orders{}},
	Providers:   []any{NewPolicy, nestix.GlobalFilter(NewGlobalFilter)},
}
