package main

import (
	"context"
	"testing"
)

func TestGreeting(t *testing.T) {
	got, err := new(Controller).Hello(context.Background(), struct{}{})
	if err != nil || got != "Hello, World!" {
		t.Fatalf("got %q, %v", got, err)
	}
}
