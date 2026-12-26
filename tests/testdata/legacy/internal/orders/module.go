package orders

import (
	"github.com/1111mp/nestix"
	"shop.test/store/internal/users"
)

var Module = nestix.Module{
	Imports:     []nestix.Module{users.Module},
	Controllers: []any{NewController},
}
