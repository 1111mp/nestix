package main

import (
	"context"
	"testing"
)

func TestGreeting(t *testing.T) {
	got, err := (&Controller{}).Hello(context.Background(), input{Name: "Ada"})
	if err != nil || got != "Hello, Ada!" {
		t.Fatalf("got %q, %v", got, err)
	}
}
