package main

import "context"

// @Controller /hello
type Controller struct{}

// @GET /world
func (*Controller) Hello(context.Context, struct{}) (string, error) { return "Hello, World!", nil }
