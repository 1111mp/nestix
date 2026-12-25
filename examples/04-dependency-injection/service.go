package main

type Service struct{ prefix string }

func NewService() *Service                  { return &Service{prefix: "Welcome, "} }
func (s *Service) Greet(name string) string { return s.prefix + name + "!" }
