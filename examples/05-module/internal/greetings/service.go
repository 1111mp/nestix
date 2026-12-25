package greetings

// @Provider
type Service struct{}

func (*Service) Greet(name string) string { return "Hello, " + name + "!" }
