package main

import (
	"context"
	"github.com/1111mp/nestix"
	"github.com/1111mp/nestix/route"
	"github.com/gin-gonic/gin"
	"log"
	"net/http"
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

// @Controller /hello
type Controller struct{}
type Input struct {
	Name string `uri:"name" binding:"required,min=2"`
}

// @GET /:name
// @UseGuards TokenGuard
func (c *Controller) Hello(_ context.Context, in Input) (string, error) {
	log.Print("controller")
	return "Hello, " + in.Name + "!", nil
}

var AppModule = nestix.Module{
	Providers:   []any{TokenGuard{}},
	Controllers: []any{Controller{}},
}

func main() {
	app := nestix.New(AppModule)
	app.SetGlobalPrefix("/api")
	app.Use(trace)
	app.UseInterceptors(observe)
	if err := app.Listen(":8080"); err != nil {
		log.Fatal(err)
	}
}
