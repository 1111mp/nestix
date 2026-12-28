package settings

type Config struct {
	Greeting struct {
		Prefix string `env:"HELLO_PREFIX" default:"Hello" validate:"required"`
	}
}
