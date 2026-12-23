package orders

import (
	"context"
	"errors"

	"github.com/1111mp/gin-app/prototype/a02/route"
)

type Creator interface {
	Create(context.Context, string, int) (Order, error)
}
type Controller struct{ svc Creator }
type input struct {
	UserID   string `json:"user_id" binding:"required"`
	Quantity int    `json:"quantity" binding:"gt=0"`
}

// @POST /orders 201
func (h Controller) Create(ctx context.Context, in input) (Order, error) {
	out, err := h.svc.Create(ctx, in.UserID, in.Quantity)
	switch {
	case errors.Is(err, ErrUser):
		return Order{}, &route.Error{Status: 404, Code: "USER_NOT_FOUND"}
	case errors.Is(err, ErrConflict):
		return Order{}, &route.Error{Status: 409, Code: "ORDER_CONFLICT"}
	default:
		return out, err
	}
}
