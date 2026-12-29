package runtime

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"testing"

	"github.com/1111mp/nestix/route"
)

type scopedComponent struct{ calls int }

func (c *scopedComponent) CanActivate(ctx context.Context, _ http.Header) (context.Context, error) {
	c.calls++
	return ctx, nil
}
func (c *scopedComponent) Transform(context.Context, any, route.ArgumentMetadata) error {
	c.calls++
	return nil
}
func (c *scopedComponent) Intercept(_ context.Context, next route.Next) (any, error) {
	c.calls++
	return next()
}
func (c *scopedComponent) Catch(context.Context, error) (*route.Error, bool) {
	c.calls++
	return nil, false
}

func TestScopedComponents(t *testing.T) {
	g := requestGraph{nodes: []Node{{Request: true, New: func() *scopedComponent { return &scopedComponent{} }}}}
	r := scopedRef{0}
	ctx, release := g.begin(t.Context())
	if _, err := r.CanActivate(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if err := r.Transform(ctx, nil, route.ArgumentMetadata{}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Intercept(ctx, func() (any, error) { return nil, nil }); err != nil {
		t.Fatal(err)
	}
	r.Catch(ctx, nil)
	v, err := r.resolve(ctx)
	if err != nil || v.(*scopedComponent).calls != 4 {
		t.Fatal(v, err)
	}
	release()
	if _, err := r.resolve(ctx); err == nil {
		t.Fatal("resolved after request ended")
	}
}

func TestScopedFailure(t *testing.T) {
	cause := errors.New("factory")
	for _, panics := range []bool{true, false} {
		calls := 0
		g := requestGraph{nodes: []Node{{Request: true, New: func() (*scopedComponent, error) {
			calls++
			if panics {
				panic("private")
			}
			return nil, cause
		}}}}
		ctx, release := g.begin(t.Context())
		r := scopedRef{0}
		func() {
			defer func() {
				if (recover() != nil) != panics {
					t.Fatal("wrong panic")
				}
			}()
			r.resolve(ctx)
		}()
		_, err := r.resolve(ctx)
		if calls != 1 || panics && !errors.Is(err, route.PanicError{}) || !panics && !errors.Is(err, cause) {
			t.Fatal(calls, err)
		}
		release()
	}
}

func TestScopedAssemblyValidation(t *testing.T) {
	nodes := []Node{{New: func() int { return 1 }, Request: true}, {New: func(int) bool { return true }, Inputs: []int{0}}}
	if _, err := Assembly(nodes, nil, nil, nil, nil, nil); err == nil {
		t.Fatal("singleton kept a request dependency")
	}
}

func BenchmarkScopedResolve(b *testing.B) {
	g := requestGraph{nodes: []Node{{New: func() int { return 1 }}, {Request: true, Inputs: []int{0}, New: func(v int) *scopedComponent { return &scopedComponent{v} }}}, shared: []reflect.Value{reflect.ValueOf(1)}}
	r := scopedRef{1}
	b.ReportAllocs()
	for b.Loop() {
		ctx, release := g.begin(b.Context())
		if _, err := r.resolve(ctx); err != nil {
			b.Fatal(err)
		}
		release()
	}
}

// Even when a cache is recycled, a retained context or a second release
// must never expose or invalidate a later request's values.
func TestScopedCacheIsolation(t *testing.T) {
	g := requestGraph{nodes: []Node{{Request: true, New: func() *scopedComponent { return &scopedComponent{} }}}}
	r := scopedRef{0}
	old, release := g.begin(t.Context())
	first, err := r.resolve(old)
	if err != nil {
		t.Fatal(err)
	}
	release()
	next, finish := g.begin(t.Context())
	defer finish()
	second, err := r.resolve(next)
	if err != nil || first == second {
		t.Fatal("request value leaked", err)
	}
	release()
	if _, err := r.resolve(old); err == nil {
		t.Fatal("released context became active")
	}
	if again, err := r.resolve(next); err != nil || again != second {
		t.Fatal("active cache corrupted", err)
	}
}
