// Package gin binds generated HTTP endpoints without exposing Gin to controllers.
package gin

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/1111mp/nestix/internal/launch"
	"github.com/1111mp/nestix/route"
	"github.com/gin-gonic/gin"
)

// Build checks registrations before any lifecycle hook starts.
func Build(prefix string, routes []route.Route) (http.Handler, error) {
	if prefix != "" && !strings.HasPrefix(prefix, "/") {
		return nil, fmt.Errorf("invalid global prefix %q: expected leading slash", prefix)
	}
	engine := gin.New()
	var dev *development
	if launch.Supervised() {
		dev = &development{engine: engine, log: launch.Development{Routes: map[string]string{}}}
		engine.Use(func(c *gin.Context) {
			c.Request.Pattern = c.FullPath()
			c.Next()
		})
	}
	group := engine.Group(prefix)
	for _, r := range routes {
		method, path, ok := strings.Cut(r.Path, " ")
		if !ok {
			method, path = http.MethodGet, r.Path
		}
		switch method {
		case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete:
		default:
			return nil, fmt.Errorf("unsupported HTTP method %q", method)
		}
		if !strings.HasPrefix(path, "/") || r.NewInput == nil || r.Invoke == nil {
			return nil, fmt.Errorf("invalid %s route %q", method, path)
		}
		if err := register(group, method, path, r); err != nil {
			return nil, err
		}
		if dev != nil {
			dev.log.Routes[r.Path] = method + " " + group.Group(path).BasePath()
		}
	}
	if dev != nil {
		return dev, nil
	}
	return engine, nil
}

func register(group *gin.RouterGroup, method, path string, r route.Route) (err error) {
	// Gin panics on conflicts. Discard the partially built engine on error.
	defer func() {
		if cause := recover(); cause != nil {
			err = fmt.Errorf("register %s %s: %v", method, path, cause)
		}
	}()
	group.Handle(method, path, func(c *gin.Context) {
		defer func() {
			if recover() != nil && !c.Writer.Written() {
				c.AbortWithStatusJSON(500, gin.H{"code": "INTERNAL"})
			}
		}()
		in := r.NewInput()
		if (method == http.MethodPost || method == http.MethodPut) && !bindJSON(c, in) {
			return
		}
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

// Bind the body before URI parameters so validation runs once on the
// complete DTO and the URL takes precedence over any JSON field.
func bindJSON(c *gin.Context, in any) bool {
	if c.ContentType() != gin.MIMEJSON {
		c.AbortWithStatusJSON(415, gin.H{"code": "UNSUPPORTED_MEDIA_TYPE"})
		return false
	}
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20))
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		c.AbortWithStatusJSON(413, gin.H{"code": "BODY_TOO_LARGE"})
		return false
	}
	body = bytes.TrimSpace(body)
	if err != nil || len(body) == 0 || body[0] != '{' || json.Unmarshal(body, in) != nil {
		c.AbortWithStatusJSON(400, gin.H{"code": "INVALID_ARGUMENT"})
		return false
	}
	return true
}
