package server

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"

	"github.com/1111mp/gin-app/prototype/a02/route"
	"github.com/gin-gonic/gin"
)

func requestBoundary(c *gin.Context) {
	c.Header("X-Request-ID", rand.Text())
	defer func() {
		if recover() != nil {
			c.Abort()
			if !c.Writer.Written() {
				fail(c, 500, "INTERNAL")
			}
		}
	}()
	c.Next()
}

func fail(c *gin.Context, status int, code string) {
	c.AbortWithStatusJSON(status, gin.H{"code": code, "message": http.StatusText(status), "request_id": c.Writer.Header().Get("X-Request-ID")})
}

func adapt(r route.Route) (gin.HandlerFunc, error) {
	// URI binding validates immediately. Reject additional sources until the
	// multi-source adapter can merge inputs before running validation.
	if r.Method != http.MethodGet {
		return nil, fmt.Errorf("unsupported method %s", r.Method)
	}
	typ := reflect.TypeOf(r.NewInput()).Elem()
	for i := 0; i < typ.NumField(); i++ {
		field := typ.Field(i)
		if field.Tag.Get("uri") == "" {
			return nil, fmt.Errorf("only URI input supported, found %s", field.Name)
		}
	}
	return func(c *gin.Context) {
		in := r.NewInput()
		if err := c.ShouldBindUri(in); err != nil {
			fail(c, 400, "INVALID_ARGUMENT")
			return
		}
		out, err := r.Invoke(c.Request.Context(), in)
		if err != nil {
			var public *route.Error
			if errors.As(err, &public) && public.Status >= 400 && public.Status <= 599 && public.Code != "" {
				fail(c, public.Status, public.Code)
			} else {
				fail(c, 500, "INTERNAL")
			}
			return
		}
		data, err := json.Marshal(out)
		if err != nil {
			fail(c, 500, "INTERNAL")
			return
		}
		c.Data(r.Status, "application/json; charset=utf-8", data)
	}, nil
}
