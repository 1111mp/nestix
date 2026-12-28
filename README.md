# Nestix

**A modular Go framework for building HTTP APIs.**

[中文](README.zh-CN.md) · [Get started](#quick-start) · [Application guide (中文)](docs/guides/README.md) · [Examples](examples/README.md) · [Architecture](docs/architecture/README.md) · [Configuration](docs/guides/configuration.md)

Nestix brings the module, controller and provider model familiar to NestJS developers to Go. Organize code by business domain, expose dependencies through Go interfaces and keep request handling in ordinary methods. Nestix checks the module graph and generates the wiring before the application starts. Gin handles HTTP and Uber Fx manages dependency lifecycles.

## A minimal application

These three files share one package and serve an endpoint that returns `"Hello, World!"`.

**`main.go`** · Create the application from the root module, set the global prefix and listen on port 8080.

~~~go
package main

import (
	"log"

	"github.com/1111mp/nestix"
)

func main() {
	app := nestix.New(AppModule)
	app.SetGlobalPrefix("/api")
	if err := app.Listen(":8080"); err != nil {
		log.Fatal(err)
	}
}
~~~

**`app.module.go`** · Register the controller in the root module.

~~~go
package main

import "github.com/1111mp/nestix"

var AppModule = nestix.Module{
	Controllers: []any{Controller{}},
}
~~~

**`controller.go`** · Declare the route with annotations. Nestix encodes the return value as JSON.

~~~go
package main

import "context"

// @Controller /hello
type Controller struct{}

// @GET /world
func (*Controller) Hello(context.Context, struct{}) (string, error) {
	return "Hello, World!", nil
}
~~~

The global prefix `/api`, controller path `/hello` and method path `/world` form the full URL. Follow the [Hello World guide](examples/01-hello-world/README.md#运行) to start `nestix dev`, then run this in another terminal.

~~~sh
curl http://127.0.0.1:8080/api/hello/world
# "Hello, World!"
~~~

## A request in Nestix

Consider `GET /api/users/u1`. The [application](examples/08-shop/main.go) sets the global prefix `/api`. The [users controller](examples/08-shop/internal/users/controller.go) declares the rest of the path, binds the ID and translates a missing user into an HTTP 404.

~~~go
// @Controller /users
type Controller struct {
	Service *Service `inject:""`
}

type getInput struct {
	ID string `uri:"id" binding:"required"`
}

// @GET /:id
func (c *Controller) Get(ctx context.Context, in getInput) (User, error) {
	u, err := c.Service.Get(ctx, in.ID)
	if errors.Is(err, ErrNotFound) {
		return User{}, &route.Error{Status: 404, Code: "USER_NOT_FOUND"}
	}
	return u, err
}
~~~

The controller receives a `*Service` through the field marked `inject:""`. The service takes a Go context and an ID, so you can test it without starting an HTTP server.

## Module boundaries

The [users module](examples/08-shop/internal/users/module.go) exports a lookup interface. The [orders module](examples/08-shop/internal/orders/module.go) imports users and requests that interface, leaving the implementation private.

~~~go
// @Discover
var Module = nestix.Module{
	Exports: []any{nestix.Export[Lookup]()},
}
~~~

`@Discover` finds components in the current package. Imports and exports stay explicit. You can also [register types and constructors directly](examples/04-dependency-injection/app.module.go). Nestix reports inaccessible dependencies during generation.

## Quick start

Use Go 1.26.4 or later and add the Go binary installation directory (default `$GOPATH/bin`) to your `PATH`. From your projects directory, install the Nestix CLI, create an app and scaffold a users module.

~~~sh
go install github.com/1111mp/nestix/cmd/nestix@v0.1.3-0.20261228025118-209d111e3e0c
nestix new shop
cd shop
nestix g module users
~~~

Replace `app.module.go` with the following to enable the module.

~~~go
package main

import (
	"github.com/1111mp/nestix"
	"shop/internal/users"
)

var AppModule = nestix.Module{
	Imports: []nestix.Module{users.Module},
}
~~~

Start the application with `nestix dev`. Once it is listening, run this in another terminal.

~~~sh
curl http://127.0.0.1:8080/api/users/u1
# {"id":"u1"}
~~~

## Development workflow

While `nestix dev` is running, save a change to regenerate, rebuild and restart automatically. With the development server stopped, run `nestix generate` to regenerate wiring on its own. Generated files live in the Git-ignored `.nestix/` directory.

Use `nestix test` to run application tests and `nestix build` to build an executable.

## Learn more

- [Application guide](docs/guides/README.md) · [Request lifecycle](docs/guides/request-lifecycle.md) (Chinese)

- [Build your first API](docs/guides/getting-started.md) (Chinese) covers installation, adding routes and testing.
- [Sixteen runnable examples](examples/README.md) progress from a single handler to a [REST API](examples/07-rest-api/README.md) and a [multi-module application](examples/08-shop/README.md).
- Working on Nestix itself? Run `make check` for framework checks and `make examples` for end-to-end HTTP tests.
