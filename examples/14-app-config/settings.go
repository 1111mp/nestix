package main

import (
	"github.com/1111mp/nestix/appconfig"
)

type Settings struct {
	Prefix string `env:"HELLO_PREFIX" default:"Hello" validate:"required"`
}

func NewSettings(lookup appconfig.Lookup) (*Settings, error) {
	return appconfig.Load[Settings](lookup)
}
