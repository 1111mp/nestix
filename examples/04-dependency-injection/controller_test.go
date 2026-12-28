package main

import (
	"context"
	"testing"
)

func TestGreeting(t *testing.T) {
	service := &Service{Formatter: &Formatter{}}
	got, err := (&Controller{Service: service}).Hello(context.Background(), input{Name: "Ada"})
	if err != nil || got != "Welcome, Ada!" {
		t.Fatalf("got %q, %v", got, err)
	}
}
