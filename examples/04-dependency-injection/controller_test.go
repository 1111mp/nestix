package main

import (
	"context"
	"testing"
)

func TestGreeting(t *testing.T) {
	service, err := NewService(NewPrefix())
	if err != nil {
		t.Fatal(err)
	}
	got, err := (&Controller{Service: service}).Hello(context.Background(), input{Name: "Ada"})
	if err != nil || got != "Welcome, Ada!" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestEmptyPrefix(t *testing.T) {
	if s, err := NewService(" "); err == nil || s != nil {
		t.Fatalf("expected startup failure, got %v, %v", s, err)
	}
}
