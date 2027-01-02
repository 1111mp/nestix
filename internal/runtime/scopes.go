package runtime

import (
	"context"
	"fmt"
	"net/http"
	"reflect"
	"sync"

	"github.com/1111mp/nestix/appconfig"
	"github.com/1111mp/nestix/route"
)

// Shared state is immutable after Fx startup. The graph never points back to
// a request. The HTTP chain resolves nodes synchronously, including filters.
type requestGraph struct {
	nodes  []Node
	shared []reflect.Value
	lookup appconfig.Lookup
}
type scopeKey struct{}
type resolution struct {
	value reflect.Value
	err   error
}
type scopeParent interface{ context.Context }

type requestScope struct {
	scopeParent
	graph  *requestGraph
	values map[int]resolution
}

// Only the cleared cache can be reused. A retained context must keep
// pointing at its original, permanently released requestScope.
var requestCaches = sync.Pool{New: func() any { return make(map[int]resolution) }}

func (g *requestGraph) begin(ctx context.Context) (context.Context, func()) {
	if ctx == nil {
		panic("cannot create context from nil parent")
	}
	s := &requestScope{ctx, g, requestCaches.Get().(map[int]resolution)}
	return s, s.release
}

// Only the parent is visible to ordinary context lookups, even after release.
func (s *requestScope) Value(key any) any {
	if _, ok := key.(scopeKey); ok {
		return s
	}
	return s.scopeParent.Value(key)
}

// Never format the mutable cache or the request graph.
func (*requestScope) String() string { return "nestix.requestScope" }
func (s *requestScope) GoString() string {
	return s.String()
}

func (s *requestScope) release() {
	values := s.values
	s.values, s.graph = nil, nil
	// Avoid retaining large maps from unusually deep request graphs.
	if values != nil && len(values) <= 8 {
		clear(values)
		requestCaches.Put(values)
	}
}

func (s *requestScope) get(ctx context.Context, id int) (result resolution) {
	if !s.graph.nodes[id].Request {
		return resolution{value: s.graph.shared[id]}
	}
	if cached, ok := s.values[id]; ok {
		return cached
	}
	// Do not retry a panicking factory if a filter needs the same dependency.
	s.values[id] = resolution{err: route.PanicError{}}
	defer func() {
		if result.err != nil || result.value.IsValid() {
			s.values[id] = result
		}
	}()
	n := &s.graph.nodes[id]
	if n.Direct != nil {
		var deps [4]any
		for i, dep := range n.Inputs {
			got := s.get(ctx, dep)
			if got.err != nil {
				return got
			}
			deps[i] = got.value.Interface()
		}
		return n.checked(reflect.ValueOf(n.Direct(n.New, deps)))
	}
	f := reflect.ValueOf(n.New)
	// Keep common constructor arguments on this call's stack. Recursive
	// resolution needs independent storage for each level of the graph.
	var local [4]reflect.Value
	args := local[:0]
	numIn := f.Type().NumIn()
	if numIn > len(local) {
		args = make([]reflect.Value, 0, numIn)
	}
	if numIn > len(n.Inputs) {
		if f.Type().In(0) == reflect.TypeFor[context.Context]() {
			args = append(args, reflect.ValueOf(ctx))
		} else {
			args = append(args, reflect.ValueOf(s.graph.lookup))
		}
	}
	for _, dep := range n.Inputs {
		got := s.get(ctx, dep)
		if got.err != nil {
			return got
		}
		args = append(args, got.value)
	}
	out := f.Call(args)
	if len(out) == 2 && !out[1].IsNil() {
		return resolution{err: fmt.Errorf("nestix [request]: %s: %w", n.Label, out[1].Interface().(error))}
	}
	return n.checked(out[0])
}

func (n *Node) checked(v reflect.Value) resolution {
	if !v.IsValid() || v.Interface() == nil || nilComponent(v.Interface()) {
		return resolution{err: fmt.Errorf("nestix [request]: %s returned nil", n.Label)}
	}
	return resolution{value: v}
}

type scopedRef struct{ id int }

func (r scopedRef) resolve(ctx context.Context) (any, error) {
	s, _ := ctx.Value(scopeKey{}).(*requestScope)
	if s == nil || s.graph == nil {
		return nil, fmt.Errorf("missing HTTP request scope for node %d", r.id)
	}
	got := s.get(ctx, r.id)
	if got.err != nil {
		return nil, got.err
	}
	return got.value.Interface(), nil
}

// NeedsEndpointScope lets the adapter exclude this unresolved component from
// middleware recovery without constructing request dependencies.
func (scopedRef) NeedsEndpointScope() bool { return true }

func (r scopedRef) CanActivate(ctx context.Context, h http.Header) (context.Context, error) {
	v, err := r.resolve(ctx)
	if err != nil {
		return ctx, err
	}
	return v.(route.Guard).CanActivate(ctx, h)
}
func (r scopedRef) Intercept(ctx context.Context, next route.Next) (any, error) {
	v, err := r.resolve(ctx)
	if err != nil {
		return nil, err
	}
	return v.(route.HTTPInterceptor).Intercept(ctx, next)
}
func (r scopedRef) Transform(ctx context.Context, input any, m route.ArgumentMetadata) error {
	v, err := r.resolve(ctx)
	if err != nil {
		return err
	}
	return v.(route.PipeTransform).Transform(ctx, input, m)
}
func (r scopedRef) Catch(ctx context.Context, cause error) (*route.Error, bool) {
	v, err := r.resolve(ctx)
	if err != nil {
		return nil, true
	}
	return v.(route.ExceptionFilter).Catch(ctx, cause)
}
