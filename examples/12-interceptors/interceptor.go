package main

import (
	"context"

	"github.com/1111mp/nestix/route"
)

func wrap(ctx context.Context, next route.Next) (any, error) {
	value, err := next()
	if err != nil {
		return nil, err
	}
	return map[string]any{"data": value}, nil
}
