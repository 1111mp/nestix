package main

type Formatter struct{}

func (*Formatter) Welcome(name string) string { return "Welcome, " + name + "!" }

type Service struct {
	Formatter *Formatter `inject:""`
}

func (s *Service) Greet(name string) string { return s.Formatter.Welcome(name) }
