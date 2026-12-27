package orders

import (
	"github.com/1111mp/nestix"
	"shop.test/store/internal/orders/auth"
	"shop.test/store/internal/users"
)

// @Discover
var Module = nestix.Module{
	Imports: []nestix.Module{users.Module, auth.Module},
}
