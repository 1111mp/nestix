package runtime

import (
	"context"
	"fmt"
	"os"
	"reflect"
	"slices"

	"github.com/1111mp/nestix/appconfig"
	"github.com/1111mp/nestix/route"
	"go.uber.org/fx"
)

// Node describes one constructor in dependency-first order. Inputs index
// earlier nodes, so two modules may independently provide the same Go type.
type Node struct {
	Request           bool
	Label             string
	GlobalPipe        bool
	GlobalGuard       bool
	GlobalFilter      bool
	GlobalInterceptor bool
	New               any
	// Direct is an optional generated call for simple request constructors.
	// New remains the source of type information for graph validation.
	Direct     func(any, [4]any) any
	DirectType any // typed nil matching the generated assertion
	Inputs     []int
	Routes     func(any) []route.Route
	Metadata   func() []route.Metadata
}

func tag(i int) string { return fmt.Sprintf(`name:"nestix%d"`, i) }

// Assembly exposes each value under its own name and all requested interface
// views. Fx.As and Self share a single constructor call, even for private types.
func Assembly(nodes []Node, routes *[]route.Route, lookup appconfig.Lookup, globals *[]route.Guard, globalFilters *[]route.ExceptionFilter, globalInterceptors *[]route.Interceptor) (fx.Option, error) {
	if lookup == nil {
		lookup = os.LookupEnv
	}
	var needsLookup, hasRequests, cloned bool
	views := make([][]reflect.Type, len(nodes))
	for i, n := range nodes {
		t := reflect.TypeOf(n.New)
		if t == nil || t.Kind() != reflect.Func || t.IsVariadic() || reflect.ValueOf(n.New).IsNil() {
			return nil, fmt.Errorf("invalid constructor at node %d", i)
		}
		hasRequests = hasRequests || n.Request
		offset := t.NumIn() - len(n.Inputs)
		if offset == 1 && n.Routes == nil && t.In(0) == reflect.TypeFor[appconfig.Lookup]() {
			needsLookup = true
		} else if offset != 0 && !(offset == 1 && n.Request && t.In(0) == reflect.TypeFor[context.Context]()) {
			return nil, fmt.Errorf("invalid constructor inputs at node %d", i)
		}
		// Only providers may return an error. Fx handles it directly, so
		// only the first result participates in dependency resolution.
		if t.NumOut() != 1 && (n.Routes != nil || t.NumOut() != 2 || t.Out(1) != reflect.TypeFor[error]()) {
			return nil, fmt.Errorf("invalid constructor results at node %d", i)
		}
		// A replacement may have a different valid signature or a named
		// function type. Only use the generated assertion on an exact match.
		if n.Direct != nil && reflect.TypeOf(n.DirectType) != t {
			if !cloned {
				nodes = slices.Clone(nodes)
				cloned = true
			}
			nodes[i].Direct = nil
		} else if n.Direct != nil && (!n.Request || offset != 0 || len(n.Inputs) > 4 || t.NumOut() != 1 || t.Out(0).Kind() != reflect.Pointer) {
			return nil, fmt.Errorf("invalid direct constructor at node %d", i)
		}
		for j, k := range n.Inputs {
			if k < 0 || k >= i {
				return nil, fmt.Errorf("invalid dependency %d at node %d", k, i)
			}
			if !n.Request && nodes[k].Request {
				return nil, fmt.Errorf("node %d cannot retain request dependency %d", i, k)
			}
			from, to := reflect.TypeOf(nodes[k].New).Out(0), t.In(j+offset)
			if from == to {
				continue
			}
			if to.Kind() != reflect.Interface || !from.Implements(to) {
				return nil, fmt.Errorf("node %d: cannot inject %s as %s", i, from, to)
			}
			if !n.Request && !slices.Contains(views[k], to) {
				views[k] = append(views[k], to)
			}
		}
	}
	var entries []route.Metadata
	for _, n := range nodes {
		if n.Metadata != nil {
			entries = append(entries, n.Metadata()...)
		}
	}
	var policy *route.Reflector
	provider := -1
	if len(entries) > 0 {
		for i, n := range nodes {
			if reflect.TypeOf(n.New).Out(0) == reflect.TypeFor[*route.Reflector]() {
				if n.Request {
					return nil, fmt.Errorf("generated metadata requires a singleton reflector")
				}
				if provider >= 0 {
					return nil, fmt.Errorf("generated metadata requires one shared *route.Reflector provider, found nodes %d and %d", provider, i)
				}
				provider = i
			}
		}
		if provider < 0 {
			var err error
			policy, err = route.NewReflector(entries...)
			if err != nil {
				return nil, err
			}
		} else {
			// Wrap a private copy so repeated applications never share policy state.
			nodes = slices.Clone(nodes)
			nodes[provider].New = withMetadata(nodes[provider].New, entries)
		}
	}
	interceptors := make([]route.Interceptor, len(nodes))
	pipes := make([]route.PipeTransform, len(nodes))
	filters := make([]route.ExceptionFilter, len(nodes))
	guards := make([]route.Guard, len(nodes))
	var opts []fx.Option
	if needsLookup {
		opts = append(opts, fx.Supply(lookup))
	}
	var graph *requestGraph
	if hasRequests {
		graph = &requestGraph{nodes: nodes, shared: make([]reflect.Value, len(nodes)), lookup: lookup}
	}
	for i, n := range nodes {
		if n.Request {
			ref := scopedRef{i}
			if n.Routes != nil {
				// Request includes controllers with transitive scoped dependencies.
				opts = append(opts, fx.Invoke(func() {
					start := len(*routes)
					*routes = append(*routes, n.Routes(ref.resolve)...)
					for j := start; j < len(*routes); j++ {
						(*routes)[j].BeginScope = graph.begin
					}
				}))
			} else {
				t := reflect.TypeOf(n.New).Out(0)
				if t.Implements(reflect.TypeFor[route.Guard]()) {
					guards[i] = ref
				}
				if t.Implements(reflect.TypeFor[route.HTTPInterceptor]()) {
					interceptors[i] = ref.Intercept
				}
				if t.Implements(reflect.TypeFor[route.ExceptionFilter]()) {
					filters[i] = ref
				}
				if t.Implements(reflect.TypeFor[route.PipeTransform]()) {
					pipes[i] = ref
				}
			}
			continue
		}
		var tags []string
		if needsLookup && reflect.TypeOf(n.New).NumIn() > len(n.Inputs) {
			tags = append(tags, "")
		}
		for _, k := range n.Inputs {
			tags = append(tags, tag(k))
		}
		annotations := []fx.Annotation{fx.ResultTags(tag(i))}
		if len(tags) > 0 {
			annotations = append(annotations, fx.ParamTags(tags...))
		}
		if len(views[i]) > 0 {
			annotations = append(annotations, fx.As(fx.Self()))
			for _, v := range views[i] {
				annotations = append(annotations, fx.As(reflect.New(v).Interface()))
			}
		}
		ctor := n.New
		if n.Label != "" && reflect.TypeOf(ctor).NumOut() == 2 {
			ctor = withProviderContext(nodes, i)
		}
		opts = append(opts, fx.Provide(fx.Annotate(ctor, annotations...)))
		// Force even leaf providers in graph order, before HTTP starts.
		input := reflect.TypeOf(n.New).Out(0)
		invoke := reflect.MakeFunc(reflect.FuncOf([]reflect.Type{input}, nil, false), func(args []reflect.Value) []reflect.Value {
			if graph != nil {
				graph.shared[i] = args[0]
			}
			if i == provider {
				policy = args[0].Interface().(*route.Reflector)
			}
			if n.Routes == nil {
				if v, ok := args[0].Interface().(route.HTTPInterceptor); ok {
					interceptors[i] = interceptorFunc(v)
				}
				if v, ok := args[0].Interface().(route.PipeTransform); ok && !nilComponent(v) {
					pipes[i] = v
				}
				filters[i], _ = args[0].Interface().(route.ExceptionFilter)
				guards[i], _ = args[0].Interface().(route.Guard)
			} else {
				*routes = append(*routes, n.Routes(args[0].Interface())...)
			}
			return nil
		})
		opts = append(opts, fx.Invoke(fx.Annotate(invoke.Interface(), fx.ParamTags(tag(i)))))
	}
	// A component may be registered after its controller. Resolve only after
	// all constructor invokes have run, using the existing Fx instances.
	if routes != nil {
		opts = append(opts, fx.Invoke(func() error {
			var globalPipes []route.PipeTransform
			var registered []route.Guard
			var registeredInterceptors []route.Interceptor
			var registeredFilters []route.ExceptionFilter
			// A scoped filter needs the original scope even if it runs only
			// on an exception. Decide before serving, never inside the chain.
			globalScope := false
			for i, node := range nodes {
				if node.Request && (node.GlobalGuard || node.GlobalPipe || node.GlobalInterceptor || node.GlobalFilter) {
					globalScope = true
				}
				if node.GlobalInterceptor {
					if interceptors[i] == nil || globalInterceptors == nil {
						return fmt.Errorf("invalid global interceptor node %d", i)
					}
					registeredInterceptors = append(registeredInterceptors, interceptors[i])
				}
				if node.GlobalPipe {
					if pipes[i] == nil {
						return fmt.Errorf("invalid global pipe node %d", i)
					}
					globalPipes = append(globalPipes, pipes[i])
				}
				if node.GlobalFilter {
					if filters[i] == nil || globalFilters == nil {
						return fmt.Errorf("invalid global filter node %d", i)
					}
					registeredFilters = append(registeredFilters, filters[i])
				}
				if node.GlobalGuard {
					if guards[i] == nil || globals == nil {
						return fmt.Errorf("invalid global guard node %d", i)
					}
					registered = append(registered, guards[i])
				}
			}
			if len(registeredInterceptors) > 0 {
				*globalInterceptors = slices.Concat(registeredInterceptors, *globalInterceptors)
			}
			if len(registeredFilters) > 0 {
				*globalFilters = slices.Concat(registeredFilters, *globalFilters)
			}
			if len(registered) > 0 {
				*globals = slices.Concat(registered, *globals)
			}
			for i := range *routes {
				r := &(*routes)[i]
				needsScope := globalScope
				if policy != nil {
					*r = r.WithReflector(policy)
				}
				for _, id := range r.InterceptorNodes {
					if id < 0 || id >= len(interceptors) || interceptors[id] == nil {
						return fmt.Errorf("%s: invalid interceptor node %d", r.Path, id)
					}
					needsScope = needsScope || nodes[id].Request
					r.Interceptors = append(r.Interceptors, interceptors[id])
				}
				if len(globalPipes) > 0 {
					r.Pipes = slices.Concat(globalPipes, r.Pipes)
				}
				for _, id := range r.PipeNodes {
					if id < 0 || id >= len(pipes) || pipes[id] == nil {
						return fmt.Errorf("%s: invalid pipe node %d", r.Path, id)
					}
					needsScope = needsScope || nodes[id].Request
					r.Pipes = append(r.Pipes, pipes[id])
				}
				for _, id := range r.FilterNodes {
					if id < 0 || id >= len(filters) || filters[id] == nil {
						return fmt.Errorf("%s: invalid filter node %d", r.Path, id)
					}
					needsScope = needsScope || nodes[id].Request
					r.Filters = append(r.Filters, filters[id])
				}
				for _, id := range r.GuardNodes {
					if id < 0 || id >= len(guards) || guards[id] == nil {
						return fmt.Errorf("%s: invalid guard node %d", r.Path, id)
					}
					needsScope = needsScope || nodes[id].Request
					r.Guards = append(r.Guards, guards[id])
				}
				if needsScope {
					r.BeginScope = graph.begin
				}
			}
			return nil
		}))
	}
	return fx.Options(opts...), nil
}

// Reject typed nil providers before taking a non-nil method value.
func interceptorFunc(v route.HTTPInterceptor) route.Interceptor {
	if nilComponent(v) {
		return nil
	}
	return v.Intercept
}

func nilComponent(v any) bool {
	value := reflect.ValueOf(v)
	switch value.Kind() {
	case reflect.Pointer, reflect.Func, reflect.Map, reflect.Slice, reflect.Chan:
		return value.IsNil()
	}
	return false
}

// Merge before Fx exposes the result to any dependent, including consumers
// that read metadata in their constructor. Preserve fallible provider errors.
func withMetadata(factory any, entries []route.Metadata) any {
	f := reflect.ValueOf(factory)
	t := f.Type()
	inputs := make([]reflect.Type, t.NumIn())
	for i := range inputs {
		inputs[i] = t.In(i)
	}
	wrapped := reflect.FuncOf(inputs, []reflect.Type{t.Out(0), reflect.TypeFor[error]()}, false)
	return reflect.MakeFunc(wrapped, func(args []reflect.Value) []reflect.Value {
		out := f.Call(args)
		if len(out) == 2 && !out[1].IsNil() {
			return out
		}
		merged, err := out[0].Interface().(*route.Reflector).WithMetadata(entries...)
		return []reflect.Value{reflect.ValueOf(merged), reflect.ValueOf(&err).Elem()}
	}).Interface()
}

// ProviderError carries a user-facing diagnostic through the Fx error chain.
type ProviderError struct {
	context string
	cause   error
}

func (e *ProviderError) Error() string {
	return fmt.Sprintf("%s: check the constructor and its configuration: %v", e.context, e.cause)
}
func (e *ProviderError) Unwrap() error { return e.cause }

// Annotate the original error before Fx/dig wraps it. Build the consumer
// description only on failure; eager providers can have no consumers.
func withProviderContext(nodes []Node, index int) any {
	n := nodes[index]
	fn := reflect.ValueOf(n.New)
	return reflect.MakeFunc(fn.Type(), func(args []reflect.Value) []reflect.Value {
		out := fn.Call(args)
		if !out[1].IsNil() {
			context := fmt.Sprintf("nestix [startup]: %s provides %s", n.Label, fn.Type().Out(0))
			for _, consumer := range nodes[index+1:] {
				j := slices.Index(consumer.Inputs, index)
				if j < 0 {
					continue
				}
				typ := reflect.TypeOf(consumer.New)
				context += fmt.Sprintf("; required by %s as %s", consumer.Label, typ.In(j+typ.NumIn()-len(consumer.Inputs)))
				break
			}
			err := &ProviderError{context: context, cause: out[1].Interface().(error)}
			out[1] = reflect.ValueOf(err)
		}
		return out
	}).Interface()
}
