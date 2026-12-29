package route

import (
	"context"
	"reflect"
)

// ArgumentMetadata describes the single merged DTO, without the pointer.
type ArgumentMetadata struct{ Metatype reflect.Type }

// PipeTransform mutates the request-local DTO pointer after binding and before
// tag validation. Providers are shared. Never retain input across requests.
type PipeTransform interface {
	Transform(ctx context.Context, input any, metadata ArgumentMetadata) error
}

// WithPipeNodes records generated providers in declaration order.
func (r Route) WithPipeNodes(ids ...int) Route {
	r.PipeNodes = ids
	return r
}
