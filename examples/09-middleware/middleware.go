package main

import (
	"github.com/gin-gonic/gin"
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
