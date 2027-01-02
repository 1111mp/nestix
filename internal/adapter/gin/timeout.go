package gin

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"reflect"
	"slices"
	"time"

	"github.com/1111mp/nestix/route"
	"github.com/gin-gonic/gin"
)

type timeoutBindingKey struct{}

// Body binding stays on the HTTP goroutine. The worker requests it at the same
// point as synchronous Next, preserving denial and interceptor short-circuits.
// Once handed over, binding must finish before the worker can use the DTO or
// mutate its request snapshot again. Network body reads are not preempted.
type timeoutBinding struct {
	context.Context
	events       chan timeoutEvent
	releaseScope func()
	diagnostic   gin.Context
}

func (b *timeoutBinding) Value(key any) any {
	if _, ok := key.(timeoutBindingKey); ok {
		return b
	}
	return b.Context.Value(key)
}

func (*timeoutBinding) String() string     { return "nestix.requestTimeout" }
func (b *timeoutBinding) GoString() string { return b.String() }

func (b *timeoutBinding) release() {
	if b.releaseScope != nil {
		b.releaseScope()
	}
}

type bindingResult struct {
	err        error
	panicValue any
}

func (b *timeoutBinding) bind(in any) error {
	reply := make(chan bindingResult, 1)
	select {
	case <-b.Done():
		return b.Err()
	case b.events <- timeoutEvent{input: in, reply: reply}:
	}
	result := <-reply
	if result.panicValue != nil {
		panic(result.panicValue)
	}
	if canceled := b.Err(); canceled != nil {
		return canceled
	}
	return result.err
}

type timeoutResult struct {
	ctx      context.Context
	out      any
	err      error
	panicked bool
}

// A body-binding request and a completed result share one event channel.
// The reply channel is allocated only for requests that actually bind a body.
type timeoutEvent struct {
	input  any
	reply  chan bindingResult
	result timeoutResult
}

func requestTimeoutEndpoint(r route.Route, chain []route.Interceptor, mapper func(error) *route.Error, validator *inputValidator, bodyLimit int64, logger *slog.Logger, timeout time.Duration) gin.HandlerFunc {
	var fields fieldPlan
	trackContext := len(r.Filters) > 0 && len(chain) > 0
	run := execution(func(ctx context.Context, c *gin.Context) (any, error) {
		if trackContext {
			rememberExecution(ctx, ctx)
		}
		in := r.NewInput()
		fields.prepare(reflect.TypeOf(in).Elem())
		binding := ctx.Value(timeoutBindingKey{}).(*timeoutBinding)
		if err := binding.Err(); err != nil {
			return nil, err
		}
		if fields.hasJSON || fields.form.typ != nil {
			if err := binding.bind(in); err != nil {
				return nil, err
			}
		} else if err := fields.bind(c, in); err != nil {
			// URL/query binding only touches the private request snapshot.
			return nil, &route.Error{Status: 400, Code: "INVALID_ARGUMENT"}
		}
		if len(r.Pipes) > 0 {
			metadata := route.ArgumentMetadata{Metatype: reflect.TypeOf(in).Elem()}
			for _, pipe := range r.Pipes {
				if err := pipe.Transform(ctx, in, metadata); err != nil {
					return nil, err
				}
			}
		}
		if err := validator.validate(in, fields.hasValidation); err != nil {
			return nil, err
		}
		return r.Invoke(ctx, in)
	})
	for i := len(chain) - 1; i >= 0; i-- {
		run = wrapInterceptor(chain[i], run, trackContext)
	}
	work := func(binding *timeoutBinding, diagnostic *gin.Context) {
		transferred := false
		defer func() {
			if !transferred {
				binding.release()
			}
		}()
		res := func() (res timeoutResult) {
			res.ctx = r.RequestContext(diagnostic.Request, diagnostic.Request.Pattern)
			defer func() {
				if cause := recover(); cause != nil {
					logFailure(logger, diagnostic, "endpoint", cause, true)
					res.err, res.panicked = route.PanicError{}, true
				}
			}()
			if r.BeginScope != nil {
				res.ctx, binding.releaseScope = r.BeginScope(res.ctx)
			}
			res.ctx, res.out, res.err, res.panicked = execute(res.ctx, diagnostic, r.Guards, run, true, len(chain) != 0, logger)
			return res
		}()
		select {
		case binding.events <- timeoutEvent{result: res}:
			// Ownership of Scope/diagnostic state moves with the result.
			transferred = true
		case <-binding.Done():
			if res.err != nil && !res.panicked && !errors.Is(res.err, context.Canceled) && !errors.Is(res.err, context.DeadlineExceeded) {
				logFailure(logger, diagnostic, "late", res.err, false)
			}
			clearExecutionContext(res.ctx)
		}
	}
	return func(c *gin.Context) {
		if c.Writer.Written() {
			c.Abort()
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), timeout)
		defer cancel()
		binding := &timeoutBinding{Context: ctx, events: make(chan timeoutEvent)}
		// Clone headers and URL so middleware post-processing cannot race with
		// business code after an early response. The network body stays HTTP-owned.
		request := c.Request.Clone(binding)
		request.Body = http.NoBody
		request.Pattern = c.FullPath()
		binding.diagnostic.Request = request
		binding.diagnostic.Params = slices.Clone(c.Params)
		go work(binding, &binding.diagnostic)
		for {
			select {
			case event := <-binding.events:
				if event.reply != nil {
					// The worker is paused until reply, including if the deadline
					// expires while reading. Restore its private context first.
					event.reply <- bindTimeoutInput(&binding.diagnostic, c, &fields, event.input, bodyLimit)
					continue
				}
				respondTimeoutResult(c, r, mapper, logger, event.result, binding)
				return
			case <-ctx.Done():
				writeRequestCancellation(c, ctx, logger)
				return
			}
		}
	}
}

func bindTimeoutInput(c, original *gin.Context, fields *fieldPlan, in any, bodyLimit int64) (result bindingResult) {
	c.Request.Body, c.Writer = original.Request.Body, original.Writer
	defer func() {
		c.Request.Body, c.Writer = http.NoBody, nil
		result.panicValue = recover()
	}()
	fields.prepare(reflect.TypeOf(in).Elem())
	result.err = fields.bindBody(c, in, bodyLimit)
	if result.err == nil && fields.bind(c, in) != nil {
		result.err = &route.Error{Status: 400, Code: "INVALID_ARGUMENT"}
	}
	return result
}

func clearExecutionContext(ctx context.Context) {
	if ctx != nil {
		if state, ok := ctx.Value(executionStateKey{}).(*executionState); ok {
			state.ctx = nil
		}
	}
}

func writeRequestCancellation(c *gin.Context, ctx context.Context, logger *slog.Logger) {
	c.Abort()
	if ctx.Err() == context.DeadlineExceeded {
		resetResponseContentHeaders(c)
		writeError(c, &route.Error{Status: http.StatusRequestTimeout, Code: "REQUEST_TIMEOUT"}, logger)
	}
}

func respondTimeoutResult(c *gin.Context, r route.Route, mapper func(error) *route.Error, logger *slog.Logger, res timeoutResult, binding *timeoutBinding) {
	// Keep cleanup outside the select loop so the compiler can use open-coded
	// defers, rather than allocating dynamic defer records on the request path.
	defer binding.release()
	defer clearExecutionContext(res.ctx)
	if binding.Err() != nil {
		writeRequestCancellation(c, binding, logger)
		return
	}
	if res.ctx == nil {
		respondError(c, nil, nil, logger)
		return
	}
	if res.err != nil {
		dispatchEndpointError(res.ctx, c, r.Filters, mapper, res.err, res.panicked, logger)
		return
	}
	if err := writeSuccess(c, r.Response, res.out, logger); err != nil && !c.Writer.Written() {
		resetResponseContentHeaders(c)
		dispatchEndpointError(res.ctx, c, r.Filters, nil, err, true, logger)
	}
}
