package policy

import "github.com/1111mp/nestix/route"

// @Decorator Roles
var AllowedRoles = route.ListKey[string]("access.roles")

var Alternate = route.ListKey[string]("access.roles")
