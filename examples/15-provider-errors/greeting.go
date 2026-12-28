package main

import (
	"errors"
	"os"
)

type Greeting struct{ Prefix string }

func NewGreeting() (*Greeting, error) {
	lang := os.Getenv("HELLO_LANGUAGE")
	switch lang {
	case "", "en":
		return &Greeting{Prefix: "Hello"}, nil
	case "fr":
		return &Greeting{Prefix: "Bonjour"}, nil
	default:
		return nil, errors.New("HELLO_LANGUAGE must be en or fr")
	}
}
