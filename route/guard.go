package route

import (
	"context"
	"net/http"
)

// Guard runs before binding. Treat headers as read-only. Return the incoming
// context or a child on success, or an error to stop the request.
type Guard interface {
	CanActivate(context.Context, http.Header) (context.Context, error)
}

// WithGuardNodes records generated provider indices in declaration order.
func (r Route) WithGuardNodes(ids ...int) Route {
	r.GuardNodes = ids
	return r
}
