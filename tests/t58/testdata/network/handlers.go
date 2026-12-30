package main

import (
	"context"
	"net/http"

	"github.com/1111mp/nestix"
	"github.com/gin-gonic/gin"
)

var AppModule = nestix.Module{Controllers: []any{Controller{}}}

// @Controller /
type Controller struct{}
type Path struct {
	ID string `uri:"id"`
}
type Message struct {
	Message string `json:"message"`
}

// @GET /
func (*Controller) Hello(context.Context, struct{}) (string, error) { return "Hello world!", nil }

// @GET /users/:id
func (*Controller) User(_ context.Context, p Path) (string, error) { return p.ID, nil }

// @POST /echo
// @HttpCode 200
func (*Controller) Echo(_ context.Context, m Message) (Message, error) { return m, nil }

func native() http.Handler {
	g := gin.New()
	g.GET("/", func(c *gin.Context) { c.JSON(200, "Hello world!") })
	g.GET("/users/:id", func(c *gin.Context) { c.JSON(200, c.Param("id")) })
	g.POST("/echo", func(c *gin.Context) {
		var m Message
		if c.ShouldBindJSON(&m) != nil {
			c.AbortWithStatus(400)
			return
		}
		c.JSON(200, m)
	})
	return g
}
