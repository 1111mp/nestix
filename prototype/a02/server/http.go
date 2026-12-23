package server

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"reflect"

	"github.com/1111mp/gin-app/prototype/a02/route"
	"github.com/gin-gonic/gin"
)

func requestBoundary(c *gin.Context) {
	id := rand.Text()
	c.Header("X-Request-ID", id)
	defer func() {
		if recover() != nil {
			respondError(c, 500, "INTERNAL", "")
		}
		// Never log raw URLs, client headers, errors or panic values.
		log.Printf("request_id=%s status=%d", id, c.Writer.Status())
	}()
	c.Next()
}

func respondError(c *gin.Context, status int, code, message string, fields ...string) {
	c.Abort()
	id := c.Writer.Header().Get("X-Request-ID")
	if c.Writer.Written() {
		log.Printf("request_id=%s error_after_write=%d", id, status)
		return
	}
	if message == "" {
		message = http.StatusText(status)
	}
	body := gin.H{"code": code, "message": message, "request_id": id}
	if len(fields) > 0 {
		body["fields"] = fields
	}
	c.JSON(status, body)
}

func invalid(c *gin.Context, key string) bool {
	if key == "" {
		respondError(c, 400, "INVALID_ARGUMENT", "")
	} else {
		respondError(c, 400, "INVALID_ARGUMENT", "", key)
	}
	return false
}

// Fail writes only explicitly public errors. A committed response is final.
func Fail(c *gin.Context, err error) {
	var public *route.Error
	if errors.As(err, &public) && public != nil && public.Status >= 400 && public.Status <= 599 && public.Code != "" {
		respondError(c, public.Status, public.Code, "")
		return
	}
	respondError(c, 500, "INTERNAL", "")
}

// JSON adapts a typed POST handler for a manually registered Gin route.
func JSON[I, O any](status int, fn func(context.Context, I) (O, error)) gin.HandlerFunc {
	h, err := adapt(route.Of("POST", "", status, "", "", fn))
	if err != nil {
		panic(err)
	}
	return h
}

func adapt(r route.Route) (gin.HandlerFunc, error) {
	if r.Method != "GET" && r.Method != "POST" || r.Status != 200 && !(r.Method == "POST" && r.Status == 201) {
		return nil, fmt.Errorf("unsupported method/status %s %d", r.Method, r.Status)
	}
	plan, err := planInput(r.Method, reflect.TypeOf(r.NewInput()).Elem())
	if err != nil {
		return nil, err
	}
	return func(c *gin.Context) {
		in := r.NewInput()
		if !plan.bind(c, in) {
			return
		}
		out, err := r.Invoke(c.Request.Context(), in)
		if err != nil {
			Fail(c, err)
			return
		}
		data, err := json.Marshal(out)
		if err != nil {
			Fail(c, errors.New("response encoding failed"))
			return
		}
		c.Data(r.Status, "application/json; charset=utf-8", data)
	}, nil
}
