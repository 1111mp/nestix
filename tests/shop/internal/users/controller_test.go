package users

import (
	"errors"
	"testing"
)

func TestGet(t *testing.T) {
	c := NewController(NewService())
	got, err := c.Get(t.Context(), getInput{ID: "u1"})
	if err != nil || got.ID != "u1" {
		t.Fatalf("u1: got %+v, %v", got, err)
	}
	if _, err := c.Get(t.Context(), getInput{ID: "missing"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing: got %v, want ErrNotFound", err)
	}
}
