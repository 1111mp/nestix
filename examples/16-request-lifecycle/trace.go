package main

import (
	"context"
	"log"
	"net/http"

	"github.com/1111mp/nestix/route"
	"github.com/gin-gonic/gin"
)

type TokenGuard struct{}

func (*TokenGuard) CanActivate(ctx context.Context, h http.Header) (context.Context, error) {
	log.Print("guard")
	if len(h.Values("Authorization")) != 1 || h.Get("Authorization") != "Bearer demo" {
		return nil, &route.Error{Status: 401, Code: "UNAUTHORIZED"}
	}
	return ctx, nil
}
func trace(c *gin.Context) {
	log.Print("middleware in")
	c.Next()
	log.Print("middleware out")
}
func observe(ctx context.Context, next route.Next) (any, error) {
	log.Print("interceptor in")
	value, err := next()
	log.Print("interceptor out, error=", err != nil)
	return value, err
}
