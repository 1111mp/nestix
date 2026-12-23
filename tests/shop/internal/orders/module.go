package orders

import (
	"github.com/1111mp/gin-app"
	"shop.test/store/internal/users"
)

var Module = ginapp.Module{
	Imports:     []ginapp.Module{users.Module},
	Controllers: []any{NewController},
}
