package greetings

import (
	"context"
	"testing"
)

func TestGreeting(t *testing.T) {
	got, err := (&Controller{Service: &Service{}}).Hello(context.Background(), input{Name: "Ada"})
	if err != nil || got != "Hello, Ada!" {
		t.Fatalf("got %q, %v", got, err)
	}
}
