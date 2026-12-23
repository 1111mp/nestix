package users

import (
	"context"
	"errors"
	"testing"
)

func TestGeneratedMethod(t *testing.T) {
	routes := new(Module).Spec()
	if len(routes) != 1 {
		t.Fatalf("expected one route, got %d", len(routes))
	}
	r := routes[0]
	if r.Method != "GET" || r.Path != "/users/:id" || r.Status != 200 {
		t.Fatalf("unexpected route %+v", r)
	}
	input := r.NewInput().(*Input)
	input.ID = "u1"
	got, err := r.Invoke(context.Background(), input)
	if err != nil || got != "u1" {
		t.Fatalf("got %v, %v", got, err)
	}
	input.ID = "missing"
	if _, err = r.Invoke(context.Background(), input); !errors.Is(err, ErrNotFound) {
		t.Fatalf("got %v", err)
	}
}
