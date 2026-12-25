package orders

import (
	"github.com/1111mp/gin-app"
	"shop.test/store/internal/users"
)

// @Discover
var Module = ginapp.Module{
	Imports: []ginapp.Module{users.Module},
}
