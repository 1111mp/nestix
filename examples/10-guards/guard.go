package main

import (
	"context"
	"net/http"

	"github.com/1111mp/nestix/route"
)

type TokenGuard struct{}

func (*TokenGuard) CanActivate(ctx context.Context, h http.Header) (context.Context, error) {
	if len(h.Values("Authorization")) != 1 || h.Get("Authorization") != "Bearer demo" {
		return nil, &route.Error{Status: 401, Code: "UNAUTHORIZED"}
	}
	return ctx, nil
}
