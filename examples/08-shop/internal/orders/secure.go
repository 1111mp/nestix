package orders

import (
	"context"
	"crypto/subtle"
	"net/http"

	"github.com/1111mp/nestix/route"
	"shop.test/store/internal/orders/auth"
)

// @Provider
type BearerTokenGuard struct{}

func (*BearerTokenGuard) CanActivate(ctx context.Context, h http.Header) (context.Context, error) {
	if len(h.Values("Authorization")) == 1 {
		switch h.Get("Authorization") {
		case "Bearer demo-bob":
			return auth.WithIdentity(ctx, auth.Identity{Name: "bob", Tenant: true}), nil
		case "Bearer demo-guest":
			return auth.WithIdentity(ctx, auth.Identity{Name: "guest"}), nil
		}
	}
	return nil, &route.Error{Status: 401, Code: "UNAUTHORIZED"}
}

// @Provider
type TenantGuard struct{}

func (*TenantGuard) CanActivate(ctx context.Context, _ http.Header) (context.Context, error) {
	if !auth.Current(ctx).Tenant {
		return nil, &route.Error{Status: 403, Code: "FORBIDDEN"}
	}
	return ctx, nil
}

// @Provider
type AdminGuard struct{}

// This guard protects Cookie-authenticated administrative writes.
func (*AdminGuard) CanActivate(ctx context.Context, h http.Header) (context.Context, error) {
	id := auth.Current(ctx)
	if !id.Admin || id.CSRF == "" || len(h.Values("X-CSRF-Token")) != 1 || subtle.ConstantTimeCompare([]byte(id.CSRF), []byte(h.Get("X-CSRF-Token"))) != 1 {
		return nil, &route.Error{Status: 403, Code: "FORBIDDEN"}
	}
	return ctx, nil
}

// @Provider
type OrderService struct{}

type result struct {
	User    string `json:"user"`
	Deleted string `json:"deleted,omitempty"`
}

func (*OrderService) view(ctx context.Context) (result, error) {
	return result{User: auth.Current(ctx).Name}, ctx.Err()
}

// @Controller /orders
type Protected struct {
	Service *OrderService `inject:""`
}

// @GET /private
// @UseGuards CookieSessionGuard, TenantGuard
func (c *Protected) Private(ctx context.Context, _ struct{}) (result, error) {
	return c.Service.view(ctx)
}

// @GET /open
// @UseGuards BearerTokenGuard, TenantGuard
func (c *Protected) Open(ctx context.Context, _ struct{}) (result, error) { return c.Service.view(ctx) }

type deleteInput struct {
	ID string `uri:"id" binding:"required"`
}

// @DELETE /:id
// @UseGuards CookieSessionGuard, TenantGuard, AdminGuard
func (c *Protected) Delete(ctx context.Context, in deleteInput) (result, error) {
	if in.ID != "1" {
		return result{}, &route.Error{Status: 404, Code: "ORDER_NOT_FOUND"}
	}
	out, err := c.Service.view(ctx)
	out.Deleted = in.ID
	return out, err
}
