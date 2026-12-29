package orders

import "context"

// @GET /extra
func (*Controller) Extra(context.Context, struct{}) (string, error) { return "extra", nil }
