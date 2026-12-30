package nestix

import (
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"slices"

	"github.com/1111mp/nestix/internal/runtime"
	"github.com/1111mp/nestix/route"
	"go.uber.org/fx"
)

// ProviderOverride is a test-only replacement for one generated provider.
type ProviderOverride struct {
	target reflect.Type
	value  any
}

// OverrideProvider selects the exact registered result type T, not an inferred
// interface view. A different concrete implementation is allowed when every
// consumer accepts it through an interface. The caller owns the supplied value.
func OverrideProvider[T any](value any) ProviderOverride {
	return ProviderOverride{reflect.TypeFor[T](), value}
}

// TestHandler constructs the generated entry graph and Gin handler without
// listening or running server lifecycle hooks. Call from the entry package
// with nestix test. Like Listen, this consumes the App. Only unique, non-request
// provider slots can be replaced. Other eager providers still run.
func (a *App) TestHandler(overrides ...ProviderOverride) (http.Handler, error) {
	if !a.used.CompareAndSwap(false, true) {
		return nil, errors.New("nestix: application already run")
	}
	if assembly == nil {
		return nil, errors.New("nestix: missing generated assembly: run nestix test in the entry package")
	}
	nodes, err := replaceProviders(assembly, overrides)
	if err != nil {
		return nil, err
	}
	var routes []route.Route
	options, err := runtime.Assembly(nodes, &routes, a.lookup, &a.middleware.Guards, &a.middleware.Filters, &a.middleware.Interceptors)
	if err != nil {
		return nil, err
	}
	if err := fx.New(fx.NopLogger, options).Err(); err != nil {
		return nil, err
	}
	return a.handler(routes)
}

// Always resolve against the original graph. A fake's type must never change
// which node a later override selects. Nested slices stay read-only.
func replaceProviders(nodes []NodeV1, overrides []ProviderOverride) ([]NodeV1, error) {
	if len(overrides) == 0 {
		return nodes, nil
	}
	out := slices.Clone(nodes)
	seen := make(map[reflect.Type]bool)
	for _, o := range overrides {
		if o.target == nil {
			return nil, errors.New("nestix: invalid provider override")
		}
		if seen[o.target] {
			return nil, fmt.Errorf("nestix: duplicate override for %v", o.target)
		}
		seen[o.target] = true
		index := -1
		for i, n := range nodes {
			if n.Routes != nil || reflect.TypeOf(n.New).Out(0) != o.target {
				continue
			}
			if index >= 0 {
				return nil, fmt.Errorf("nestix: ambiguous override for %v: %s and %s", o.target, nodes[index].Label, n.Label)
			}
			index = i
		}
		if index < 0 {
			return nil, fmt.Errorf("nestix: no provider registered for %v", o.target)
		}
		if nodes[index].Request {
			return nil, fmt.Errorf("nestix: cannot override request-scoped %s with a shared value", nodes[index].Label)
		}
		factory, err := o.factory(nodes, index)
		if err != nil {
			return nil, err
		}
		out[index].New, out[index].Inputs = factory, nil
	}
	return out, nil
}

func (o ProviderOverride) factory(nodes []NodeV1, index int) (any, error) {
	v := reflect.ValueOf(o.value)
	switch v.Kind() {
	case reflect.Invalid, reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		if !v.IsValid() || v.IsNil() {
			return nil, fmt.Errorf("nestix: nil override for %v", o.target)
		}
	}
	result := o.target
	if !v.Type().AssignableTo(result) {
		// Never weaken a declared interface contract or replace an unused
		// provider with an unrelated value. Check the original edges even if
		// a downstream provider is also being replaced.
		used := false
		for _, consumer := range nodes[index+1:] {
			for j, dep := range consumer.Inputs {
				if dep != index {
					continue
				}
				t := reflect.TypeOf(consumer.New)
				want := t.In(t.NumIn() - len(consumer.Inputs) + j)
				if want.Kind() != reflect.Interface || !v.Type().Implements(want) {
					return nil, fmt.Errorf("nestix: override for %v provides %v, but %s requires %v", o.target, v.Type(), consumer.Label, want)
				}
				used = true
			}
		}
		if !used || o.target.Kind() == reflect.Interface || o.target == reflect.TypeFor[*route.Reflector]() {
			return nil, fmt.Errorf("nestix: override for %v cannot use %v", o.target, v.Type())
		}
		result = v.Type()
	}
	t := reflect.FuncOf(nil, []reflect.Type{result}, false)
	return reflect.MakeFunc(t, func([]reflect.Value) []reflect.Value { return []reflect.Value{v} }).Interface(), nil
}
