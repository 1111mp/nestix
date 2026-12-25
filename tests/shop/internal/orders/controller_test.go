package orders

import (
	"context"
	"errors"
	"testing"

	"shop.test/store/internal/users"
)

func TestLookup(t *testing.T) {
	c := &Controller{Users: &users.Service{}}
	got, err := c.Get(t.Context(), getInput{ID: "u1"})
	if err != nil || got.ID != "u1" {
		t.Fatalf("u1: got %+v, %v", got, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.Get(ctx, getInput{ID: "u1"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled: got %v, want context.Canceled", err)
	}
}
