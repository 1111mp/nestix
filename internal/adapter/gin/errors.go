package gin

import (
	"context"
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
	c.JSON(public.Status, struct {
		Code string `json:"code"`
	}{Code: public.Code})
}

// Keep one dispatch attempt. A filter failure reaches recoverRequest and cannot
// re-enter this chain. Internal failures bypass business error mapping.
func dispatchEndpointError(ctx context.Context, c *gin.Context, filters []route.ExceptionFilter, mapper func(error) *route.Error, err error, internal bool) {
	if c.Writer.Written() {
		c.Abort()
		return
	}
	for i := len(filters) - 1; i >= 0; i-- {
		if public, ok := filters[i].Catch(ctx, err); ok {
			writeError(c, public)
			return
		}
	}
	if internal {
		respondError(c, nil, nil)
		return
	}
	respondError(c, mapper, err)
}

func encodeResponse(out any) (data []byte, err error) {
	defer func() {
		if recover() != nil {
			data = nil
			err = &route.ResponseEncodingError{Cause: route.PanicError{}}
		}
	}()
	data, cause := marshalResponse(out)
	if cause != nil {
		return nil, &route.ResponseEncodingError{Cause: cause}
	}
	return data, nil
}

func resetResponseContentHeaders(c *gin.Context) {
	headers := c.Writer.Header()
	for key := range headers {
		switch http.CanonicalHeaderKey(key) {
		case "Content-Type", "Content-Length", "Content-Disposition", "Content-Encoding", "Content-Language", "Content-Range", "Transfer-Encoding", "Trailer", "Location":
			delete(headers, key)
		}
	}
}

// This final endpoint boundary prevents a failed Filter or mapper from being
// dispatched again as a middleware panic. Middleware post-processing resumes
// after the endpoint has produced its safe response.
func recoverEndpointBoundary(c *gin.Context) {
	if recover() != nil {
		respondError(c, nil, nil)
	}
}

func recoverMiddlewareWithFilters(filters []route.ExceptionFilter) gin.HandlerFunc {
	return func(c *gin.Context) {
		// If middleware error handling itself fails, never enter the Filter chain again.
		defer recoverEndpointBoundary(c)
		defer func() {
			if recover() != nil {
				if c.Writer.Written() {
					c.Abort()
					return
				}
				resetResponseContentHeaders(c)
				ctx := (route.Route{}).RequestContext(c.Request, c.FullPath())
				dispatchEndpointError(ctx, c, filters, nil, route.PanicError{}, true)
			}
		}()
		c.Next()
	}
}

var notFoundResponse = []byte(`{"code":"NOT_FOUND"}`)

// NoRoute runs only after routing fails. Keep its own boundary so a failed
// Filter cannot be dispatched again as a middleware panic.
func notFoundHandler(filters []route.ExceptionFilter) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer recoverEndpointBoundary(c)
		if c.Writer.Written() {
			c.Abort()
			return
		}
		resetResponseContentHeaders(c)
		if len(filters) > 0 {
			ctx := (route.Route{}).RequestContext(c.Request, "")
			for i := len(filters) - 1; i >= 0; i-- {
				if public, ok := filters[i].Catch(ctx, route.NotFoundError{}); ok {
					writeError(c, public)
					return
				}
			}
		}
		// The default body is constant; avoid a map and JSON encoding per miss.
		c.Abort()
		c.Header("Content-Type", "application/json; charset=utf-8")
		c.Status(http.StatusNotFound)
		_, _ = c.Writer.Write(notFoundResponse)
	}
}
