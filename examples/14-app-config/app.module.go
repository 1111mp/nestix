package main

import (
	"example.com/14-app-config/orders"
	"example.com/14-app-config/settings"
	"example.com/14-app-config/users"
	"github.com/1111mp/nestix"
	"github.com/1111mp/nestix/appconfig"
)

var AppModule = nestix.Module{
	Imports: []nestix.Module{
		appconfig.ForRoot[settings.Config](),
		users.Module,
		orders.Module,
	},
}
