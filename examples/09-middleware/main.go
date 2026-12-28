package main

import (
	"context"
	"github.com/1111mp/nestix"
	"github.com/gin-gonic/gin"
	"log"
)

func mark(c *gin.Context) {
	c.Header("X-Example", "hello")
	c.Next()
}
func checkPreview(c *gin.Context) {
	if c.GetHeader("X-Preview") != "yes" {
		c.AbortWithStatusJSON(403, gin.H{"code": "PREVIEW_ONLY"})
		return
	}
	c.Next()
}

// @Controller /hello
type Controller struct{}
type Input struct {
	Name string `uri:"name" binding:"required"`
}

// @GET /:name
func (c *Controller) Hello(_ context.Context, in Input) (string, error) {
	return "Hello, " + in.Name + "!", nil
}

var AppModule = nestix.Module{
	Controllers: []any{Controller{}},
}

func main() {
	app := nestix.New(AppModule)
	app.SetGlobalPrefix("/api")
	app.Use(mark)
	app.UseFor("GET", "/hello/:name", checkPreview)
	if err := app.Listen(":8080"); err != nil {
		log.Fatal(err)
	}
}
