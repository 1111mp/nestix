package gin

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"runtime/debug"

	"github.com/1111mp/nestix/route"
	"github.com/gin-gonic/gin"
)

// Keep recovery outside the chain so it also covers middleware and mapping.
// Never pass a raw panic value to Filters/mappers or re-enter a failed mapper.
func recoverRequest(c *gin.Context) {
	defer func() {
		if recover() != nil {
			respondError(c, nil, nil, nil)
		}
	}()
	c.Next()
}

func recoverRequestWithLogger(logger *slog.Logger) gin.HandlerFunc {
	if logger == nil {
		return recoverRequest
	}
	return func(c *gin.Context) {
		defer recoverEndpointBoundary(c, logger)
		c.Next()
	}
}

// Logging is synchronous, contains no request body/query/headers, and must not
// change response handling even if a user Handler panics. Only panic faults
// collect stacks, after checking the configured level.
func logFailure(logger *slog.Logger, c *gin.Context, boundary string, cause any, panicked bool) {
	if logger == nil {
		return
	}
	defer func() { _ = recover() }()
	ctx := c.Request.Context()
	if !logger.Enabled(ctx, slog.LevelError) {
		return
	}
	status, committed, pattern := 0, false, c.FullPath()
	if c.Writer != nil {
		status, committed = c.Writer.Status(), c.Writer.Written()
	} else {
		// Timeout workers only own a request snapshot, never a live writer.
		// Zero means the response status is unavailable at this boundary.
		pattern = c.Request.Pattern
	}
	attrs := []slog.Attr{
		slog.String("boundary", boundary),
		slog.String("method", c.Request.Method),
		slog.String("pattern", pattern),
		slog.Int("status_at_fault", status),
		slog.Bool("committed", committed),
		slog.Bool("panic", panicked),
		slog.Any("cause", cause),
	}
	if panicked {
		attrs = append(attrs, slog.String("stack", string(debug.Stack())))
	}
	logger.LogAttrs(ctx, slog.LevelError, "nestix: HTTP fault", attrs...)
}

func respondError(c *gin.Context, mapper func(error) *route.Error, err error, logger *slog.Logger) {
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
	if public == nil && err != nil {
		logFailure(logger, c, "unhandled", err, false)
	}
	writeError(c, public, logger)
}

func writeError(c *gin.Context, public *route.Error, logger *slog.Logger) {
	c.Abort()
	if c.Writer.Written() {
		return
	}
	if public == nil || public.Status < 400 || public.Status > 599 || public.Code == "" {
		public = &route.Error{Status: http.StatusInternalServerError, Code: "INTERNAL"}
	}
	previousErrors := len(c.Errors)
	c.JSON(public.Status, struct {
		Code string `json:"code"`
	}{Code: public.Code})
	for _, failure := range c.Errors[previousErrors:] {
		logFailure(logger, c, "write", failure.Err, false)
	}
}

// Keep one dispatch attempt. A filter failure reaches recoverRequest and cannot
// re-enter this chain. Internal failures bypass business error mapping.
func dispatchEndpointError(ctx context.Context, c *gin.Context, filters []route.ExceptionFilter, mapper func(error) *route.Error, err error, internal bool, logger *slog.Logger) {
	if c.Writer.Written() {
		c.Abort()
		return
	}
	for i := len(filters) - 1; i >= 0; i-- {
		if public, ok := filters[i].Catch(ctx, err); ok {
			writeError(c, public, logger)
			return
		}
	}
	if internal {
		respondError(c, nil, nil, logger)
		return
	}
	respondError(c, mapper, err, logger)
}

func encodeResponse(out any, c *gin.Context, logger *slog.Logger) (data []byte, err error) {
	defer func() {
		if cause := recover(); cause != nil {
			logFailure(logger, c, "encode", cause, true)
			data = nil
			err = &route.ResponseEncodingError{Cause: route.PanicError{}}
		}
	}()
	data, cause := marshalResponse(out)
	if cause != nil {
		logFailure(logger, c, "encode", cause, false)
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
func recoverEndpointBoundary(c *gin.Context, logger *slog.Logger) {
	if cause := recover(); cause != nil {
		logFailure(logger, c, "recovery", cause, true)
		respondError(c, nil, nil, logger)
	}
}

func recoverMiddlewareWithFilters(filters []route.ExceptionFilter, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		// If middleware error handling itself fails, never enter the Filter chain again.
		defer recoverEndpointBoundary(c, logger)
		defer func() {
			if cause := recover(); cause != nil {
				logFailure(logger, c, "middleware", cause, true)
				if c.Writer.Written() {
					c.Abort()
					return
				}
				resetResponseContentHeaders(c)
				ctx := (route.Route{}).RequestContext(c.Request, c.FullPath())
				dispatchEndpointError(ctx, c, filters, nil, route.PanicError{}, true, logger)
			}
		}()
		c.Next()
	}
}

var notFoundResponse = []byte(`{"code":"NOT_FOUND"}`)

// NoRoute runs only after routing fails. Keep its own boundary so a failed
// Filter cannot be dispatched again as a middleware panic.
func notFoundHandler(filters []route.ExceptionFilter, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer recoverEndpointBoundary(c, logger)
		if c.Writer.Written() {
			c.Abort()
			return
		}
		resetResponseContentHeaders(c)
		if len(filters) > 0 {
			ctx := (route.Route{}).RequestContext(c.Request, "")
			for i := len(filters) - 1; i >= 0; i-- {
				if public, ok := filters[i].Catch(ctx, route.NotFoundError{}); ok {
					writeError(c, public, logger)
					return
				}
			}
		}
		// The default body is constant; avoid a map and JSON encoding per miss.
		c.Abort()
		c.Header("Content-Type", "application/json; charset=utf-8")
		c.Status(http.StatusNotFound)
		if _, err := c.Writer.Write(notFoundResponse); err != nil {
			_ = c.Error(err)
			logFailure(logger, c, "write", err, false)
		}
	}
}
