package main

import (
	"errors"
	"strings"

	"github.com/1111mp/nestix/appconfig"
)

type Settings struct {
	Prefix string `env:"NESTIX_EXAMPLE_PREFIX" default:"Welcome, " validate:"required"`
}

func NewSettings(lookup appconfig.Lookup) (*Settings, error) { return appconfig.Load[Settings](lookup) }

type Service struct{ prefix string }

func NewService(cfg *Settings) (*Service, error) {
	if strings.TrimSpace(cfg.Prefix) == "" {
		return nil, errors.New("greeting prefix is required")
	}
	return &Service{prefix: cfg.Prefix}, nil
}

func (s *Service) Greet(name string) string { return s.prefix + name + "!" }
