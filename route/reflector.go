package route

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
)

// Scalar limits metadata to immutable primitive values and named equivalents.
type Scalar interface {
	~string | ~bool | ~int | ~int8 | ~int16 | ~int32 | ~int64 |
		~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64 | ~float32 | ~float64
}

// Key reads values of type T and merges them into M. Each constructor call
// creates a distinct key, even when the diagnostic names match.
type Key[T, M any] struct {
	id    *string
	clone func(T) T
	merge func(M, T) M
}

// ScalarKey collects defined values into a slice when merged.
func ScalarKey[T Scalar](name string) Key[T, []T] {
	return Key[T, []T]{&name, func(value T) T { return value }, func(result []T, value T) []T {
		return append(result, value)
	}}
}

// ListKey concatenates lists in target order, preserving duplicates.
func ListKey[T Scalar](name string) Key[[]T, []T] {
	return Key[[]T, []T]{&name, slices.Clone[[]T], func(result, value []T) []T {
		if result == nil {
			return slices.Clone(value)
		}
		return append(result, value...)
	}}
}

// ObjectKey merges maps in target order. Later entries win.
func ObjectKey[T Scalar](name string) Key[map[string]T, map[string]T] {
	return Key[map[string]T, map[string]T]{&name, maps.Clone[map[string]T], func(result, value map[string]T) map[string]T {
		if result == nil {
			return maps.Clone(value)
		}
		maps.Copy(result, value)
		return result
	}}
}

type lookup struct {
	id     *string
	target Target
}

// Metadata is a declaration for one key and target.
type Metadata struct {
	index lookup
	value any
}

// On snapshots value for registration with NewReflector.
func (key Key[T, M]) On(target Target, value T) Metadata {
	if key.id == nil {
		return Metadata{}
	}
	return Metadata{lookup{key.id, target}, key.clone(value)}
}

// Reflector is an immutable metadata index safe for concurrent reads.
type Reflector struct {
	values map[lookup]any
}

// NewReflector rejects invalid targets and duplicate declarations at startup.
func NewReflector(entries ...Metadata) (*Reflector, error) {
	return (&Reflector{}).WithMetadata(entries...)
}

// WithMetadata returns a new index without mutating the original reflector.
// A duplicate target/key pair is always an error.
func (r *Reflector) WithMetadata(entries ...Metadata) (*Reflector, error) {
	if r == nil {
		return nil, fmt.Errorf("nil metadata reflector")
	}
	values := make(map[lookup]any, len(r.values)+len(entries))
	maps.Copy(values, r.values)
	for _, entry := range entries {
		index := entry.index
		if index.id == nil || index.target.Type == nil {
			return nil, fmt.Errorf("invalid metadata key or target")
		}
		if name := index.target.Method; name != "" {
			if _, ok := reflect.PointerTo(index.target.Type).MethodByName(name); !ok {
				return nil, fmt.Errorf("metadata %q: unknown exported method %v.%s", *index.id, index.target.Type, name)
			}
		}
		if _, exists := values[index]; exists {
			return nil, fmt.Errorf("duplicate metadata %q on %v", *index.id, index.target)
		}
		values[index] = entry.value
	}
	return &Reflector{values}, nil
}

// Result preserves the distinction between absent and explicit zero values.
type Result[T any] struct {
	Value   T
	Defined bool
}

// Get returns a copy of the value and whether it was declared.
func (key Key[T, M]) Get(reflector *Reflector, target Target) (T, bool) {
	value, found := reflector.values[lookup{key.id, target}].(T)
	if !found {
		var zero T
		return zero, false
	}
	return key.clone(value), true
}

// GetAll preserves target positions, including missing values.
func (key Key[T, M]) GetAll(reflector *Reflector, targets ...Target) []Result[T] {
	results := make([]Result[T], len(targets))
	for index, target := range targets {
		results[index].Value, results[index].Defined = key.Get(reflector, target)
	}
	return results
}

// GetAllAndOverride returns the first defined value in caller order.
func (key Key[T, M]) GetAllAndOverride(reflector *Reflector, targets ...Target) (T, bool) {
	for _, target := range targets {
		if value, found := key.Get(reflector, target); found {
			return value, true
		}
	}
	var zero T
	return zero, false
}

// GetAllAndMerge skips missing targets and returns the zero value of M and false if none are defined.
func (key Key[T, M]) GetAllAndMerge(reflector *Reflector, targets ...Target) (M, bool) {
	var merged M
	var defined bool
	for _, target := range targets {
		if value, found := reflector.values[lookup{key.id, target}].(T); found {
			merged = key.merge(merged, value)
			defined = true
		}
	}
	return merged, defined
}
