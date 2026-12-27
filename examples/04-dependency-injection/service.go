package main

import (
	"errors"
	"strings"
)

type Prefix string

func NewPrefix() Prefix { return "Welcome, " }

type Service struct{ prefix string }

func NewService(prefix Prefix) (*Service, error) {
	if strings.TrimSpace(string(prefix)) == "" {
		return nil, errors.New("greeting prefix is required")
	}
	return &Service{prefix: string(prefix)}, nil
}

func (s *Service) Greet(name string) string { return s.prefix + name + "!" }
