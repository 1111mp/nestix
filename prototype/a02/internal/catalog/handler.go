package catalog

import "context"

// @Controller /catalog
type Controller struct{}
type empty struct{}

// @GET /
func (Controller) List(context.Context, empty) ([]string, error) {
	return []string{"book"}, nil
}
