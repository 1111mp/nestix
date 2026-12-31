package main

import (
	"context"
	"github.com/1111mp/nestix"
	"github.com/1111mp/nestix/route"
)

var AppModule = nestix.Module{Controllers: []any{Controller{}}}

func main() {
	if err := nestix.New(AppModule).Listen(":8080"); err != nil {
		panic(err)
	}
}

// @Controller /orders
type Controller struct{}
type Path struct {
	ID string `uri:"id"`
}
type Query struct {
	Expand string `query:"expand"`
}
type DTO struct {
	ID     string `uri:"id"`
	Expand string `query:"expand"`
}
type Checked struct {
	Expand string `query:"expand" binding:"required,oneof=items total"`
}

func snapshot(ctx context.Context) string {
	ex, _ := route.ExecutionFrom(ctx)
	return ex.Request().Header.Get("Accept")
}
func result(id, expand, accept string) (string, error) {
	if id == "" || expand == "" || accept == "" {
		return "", &route.Error{Status: 400, Code: "INVALID_ARGUMENT"}
	}
	return id + "/" + expand + "/" + accept, nil
}

// @GET /simple
func (*Controller) Simple(context.Context, struct{}) (string, error) { return "ok", nil }

// @GET /unread/:id
func (*Controller) Unread(context.Context, struct{}) (string, error) { return "ok", nil }

// @GET /path/:id
func (*Controller) Path(_ context.Context, in Path) (string, error) { return in.ID, nil }

// @GET /query/:id
func (*Controller) Query(_ context.Context, in Query) (string, error) { return in.Expand, nil }

// @GET /dto/:id
func (*Controller) DTO(_ context.Context, in DTO) (string, error) {
	return in.ID + "/" + in.Expand, nil
}

// @GET /validate/:id
func (*Controller) Validate(_ context.Context, in Checked) (string, error) { return in.Expand, nil }

// @GET /request/:id
func (*Controller) Request(ctx context.Context, _ struct{}) (string, error) {
	ex, _ := route.ExecutionFrom(ctx)
	return ex.Request().Method, nil
}

// @GET /header/:id
func (*Controller) Header(ctx context.Context, _ struct{}) (string, error) { return snapshot(ctx), nil }

// @GET /read/:id
func (*Controller) Read(ctx context.Context, in DTO) (string, error) {
	return result(in.ID, in.Expand, snapshot(ctx))
}

// @GET /twice/:id
func (*Controller) Twice(ctx context.Context, _ struct{}) (string, error) {
	ex, _ := route.ExecutionFrom(ctx)
	first := ex.Request().Header.Get("Accept")
	if first != ex.Request().Header.Get("Accept") {
		return "", &route.Error{Status: 500}
	}
	return first, nil
}
