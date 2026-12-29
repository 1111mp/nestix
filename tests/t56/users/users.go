package users

import (
	"context"
	"net/http"

	"example.com/t56/settings"
	"github.com/1111mp/nestix"
	"github.com/1111mp/nestix/route"
)

type Identity struct {
	Account string `json:"account"`
	Role    string `json:"role"`
}

func NewIdentity(ctx context.Context, cfg *settings.Config) *Identity {
	ex, _ := route.ExecutionFrom(ctx)
	auth := ex.Request().Header.Values("Authorization")
	if len(auth) == 1 && cfg.BuyerToken != cfg.ReaderToken {
		switch auth[0] {
		case "Bearer " + cfg.BuyerToken:
			return &Identity{"alice", "buyer"}
		case "Bearer " + cfg.ReaderToken:
			return &Identity{"bob", "reader"}
		}
	}
	return &Identity{}
}

type BuyerGuard struct {
	User *Identity `inject:""`
}

func (g *BuyerGuard) CanActivate(ctx context.Context, _ http.Header) (context.Context, error) {
	if g.User.Account == "" {
		return nil, &route.Error{Status: 401, Code: "UNAUTHORIZED"}
	}
	if g.User.Role != "buyer" {
		return nil, &route.Error{Status: 403, Code: "FORBIDDEN"}
	}
	return ctx, nil
}

// @Controller /users
type Controller struct {
	User *Identity `inject:""`
}

// @GET /me
func (c *Controller) Me(context.Context, struct{}) (Identity, error) {
	if c.User.Account == "" {
		return Identity{}, &route.Error{Status: 401, Code: "UNAUTHORIZED"}
	}
	return *c.User, nil
}

var Module = nestix.Module{
	Providers:   []any{nestix.RequestScoped(NewIdentity), BuyerGuard{}},
	Controllers: []any{Controller{}},
	Exports:     []any{nestix.Export[*Identity](), nestix.Export[*BuyerGuard]()},
}
