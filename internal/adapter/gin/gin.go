// Package gin binds generated GET endpoints without exposing Gin to controllers.
package gin

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/1111mp/gin-app/route"
	"github.com/gin-gonic/gin"
)

// Build checks registrations before any lifecycle hook starts.
func Build(prefix string, routes []route.Route) (http.Handler, error) {
	if prefix != "" && !strings.HasPrefix(prefix, "/") {
		return nil, fmt.Errorf("invalid global prefix %q: expected leading slash", prefix)
	}
	engine := gin.New()
	group := engine.Group(prefix)
	for _, r := range routes {
		if !strings.HasPrefix(r.Path, "/") || r.NewInput == nil || r.Invoke == nil {
			return nil, fmt.Errorf("invalid GET route %q", r.Path)
		}
		if err := register(group, r); err != nil {
			return nil, err
		}
	}
	return engine, nil
}

func register(group *gin.RouterGroup, r route.Route) (err error) {
	// Gin panics on conflicts. Discard the partially built engine on error.
	defer func() {
		if cause := recover(); cause != nil {
			err = fmt.Errorf("register GET %s: %v", r.Path, cause)
		}
	}()
	group.GET(r.Path, func(c *gin.Context) {
		defer func() {
			if recover() != nil && !c.Writer.Written() {
				c.AbortWithStatusJSON(500, gin.H{"code": "INTERNAL"})
			}
		}()
		in := r.NewInput()
		if err := c.ShouldBindUri(in); err != nil {
			c.AbortWithStatusJSON(400, gin.H{"code": "INVALID_ARGUMENT"})
			return
		}
		out, err := r.Invoke(c.Request.Context(), in)
		if err != nil {
			var public *route.Error
			if errors.As(err, &public) && public != nil && public.Status >= 400 && public.Status <= 599 && public.Code != "" {
				c.AbortWithStatusJSON(public.Status, gin.H{"code": public.Code})
			} else {
				c.AbortWithStatusJSON(500, gin.H{"code": "INTERNAL"})
			}
			return
		}
		data, err := json.Marshal(out)
		if err != nil {
			c.AbortWithStatusJSON(500, gin.H{"code": "INTERNAL"})
			return
		}
		c.Data(200, "application/json; charset=utf-8", data)
	})
	return nil
}
