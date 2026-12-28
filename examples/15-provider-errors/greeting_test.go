package main

import "testing"

func TestGreetingStartup(t *testing.T) {
	t.Setenv("HELLO_LANGUAGE", "es")
	if g, err := NewGreeting(); err == nil || g != nil {
		t.Fatal("unsupported language must stop initialization")
	}
	t.Setenv("HELLO_LANGUAGE", "fr")
	if g, err := NewGreeting(); err != nil || g == nil || g.Prefix != "Bonjour" {
		t.Fatalf("cannot initialize French greeting: %v", err)
	}
}
