package gin

import (
	"errors"
	"net/http"

	"github.com/1111mp/nestix/route"
	"github.com/gin-gonic/gin"
)

// Keep recovery outside the chain so it also covers middleware and mapping.
// Never pass a panic value to application code or re-enter a failed mapper.
func recoverRequest(c *gin.Context) {
	defer func() {
		if recover() != nil {
			respondError(c, nil, nil)
		}
	}()
	c.Next()
}

func respondError(c *gin.Context, mapper func(error) *route.Error, err error) {
	if c.Writer.Written() {
		c.Abort()
		return
	}

	var public *route.Error
	if mapper != nil {
		public = mapper(err)
	}
	if public == nil {
		public, _ = errors.AsType[*route.Error](err)
	}
	writeError(c, public)
}

func writeError(c *gin.Context, public *route.Error) {
	c.Abort()
	if c.Writer.Written() {
		return
	}
	if public == nil || public.Status < 400 || public.Status > 599 || public.Code == "" {
		public = &route.Error{Status: http.StatusInternalServerError, Code: "INTERNAL"}
	}
	c.JSON(public.Status, gin.H{"code": public.Code})
}
