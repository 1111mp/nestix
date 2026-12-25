package greetings

import (
	"context"
	"testing"
)

func TestGreeting(t *testing.T) {
	got, err := (&Controller{Names: fakeNames{}}).Hello(context.Background(), input{Name: "Ada"})
	if err != nil || got != "Hello, Dr. Ada!" {
		t.Fatalf("got %q, %v", got, err)
	}
}

type fakeNames struct{}

func (fakeNames) Format(s string) string { return "Dr. " + s }
