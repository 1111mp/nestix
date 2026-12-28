package main

import (
	"example.com/17-dynamic-modules/greeting"
	"example.com/17-dynamic-modules/hello"

	"github.com/1111mp/nestix"
	"github.com/1111mp/nestix/appconfig"
)

type Settings struct {
	Prefix string `env:"GREETING_PREFIX" default:"Hello" validate:"required"`
}

func greetingOptions(cfg *Settings) (greeting.Options, error) {
	return greeting.Options{Prefix: cfg.Prefix}, nil
}

var AppModule = nestix.Module{
	Imports: []nestix.Module{
		appconfig.ForRoot[Settings](),
		greeting.ForRootAsync(greetingOptions),
		hello.Module,
	},
}
