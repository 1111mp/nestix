# Nestix

**Nestix 是面向 HTTP API 的模块化 Go 框架。**

[English](README.md) · [快速开始](#快速开始) · [应用开发指南](docs/guides/README.md) · [示例](examples/README.md) · [配置参考](docs/guides/configuration.md)

Nestix 借鉴 NestJS 的模块、控制器和服务提供者模型。团队可以按业务领域拆分模块，用 Go 接口共享能力，用普通方法处理请求。Nestix 在应用启动前检查模块依赖并生成装配代码，运行时由 Gin 处理 HTTP 请求，Uber Fx 管理依赖的生命周期。

## 最小应用

下面三个文件放在同一个包里，就能提供一个返回 `"Hello, World!"` 的接口。

**`main.go`** · 用根模块创建应用，设置全局前缀并监听 8080 端口。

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

**`app.module.go`** · 在根模块中注册控制器。

~~~go
package main

import "github.com/1111mp/nestix"

var AppModule = nestix.Module{
	Controllers: []any{Controller{}},
}
~~~

**`controller.go`** · 用注解声明路径，方法的返回值会被编码为 JSON。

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

全局前缀 `/api`、控制器路径 `/hello` 和方法路径 `/world` 拼成了完整地址。按 [Hello World 运行指南](examples/01-hello-world/README.md#运行) 启动 `nestix dev` 后，在另一个终端请求接口。

~~~sh
curl http://127.0.0.1:8080/api/hello/world
# "Hello, World!"
~~~

## 一次请求如何进入业务代码

以 `GET /api/users/u1` 为例。[应用入口](examples/08-shop/main.go) 设置全局前缀 `/api`，[用户控制器](examples/08-shop/internal/users/controller.go) 声明剩余路径、读取用户 ID，并将用户不存在的业务错误转换为 HTTP 404。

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

Nestix 为标有 `inject:""` 的字段注入 `*Service`。服务方法只接收上下文和用户 ID，测试业务逻辑时无需启动 HTTP 服务。

## 模块之间如何协作

[用户模块](examples/08-shop/internal/users/module.go) 对外导出查询接口。[订单模块](examples/08-shop/internal/orders/module.go) 导入用户模块后就能注入该接口，用户查询的具体实现仍留在模块内部。

~~~go
// @Discover
var Module = nestix.Module{
	Exports: []any{nestix.Export[Lookup]()},
}
~~~

`@Discover` 在当前包内发现组件，模块的导入和导出仍由开发者显式声明。也可以[直接注册类型和构造函数](examples/04-dependency-injection/app.module.go)。如果模块引用了不可见的依赖，Nestix 会在生成阶段报错。

## 快速开始

使用 Go 1.26.4 或更高版本，确保 Go 的可执行文件安装目录（默认为 `$GOPATH/bin`）已加入 `PATH`。在存放项目的目录中安装 Nestix CLI、创建应用并生成用户模块。

~~~sh
go install github.com/1111mp/nestix/cmd/nestix@v0.3.0
nestix new shop
cd shop
nestix g module users
~~~

将 `app.module.go` 替换为以下内容，接入用户模块。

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

运行 `nestix dev` 启动应用。看到服务开始监听后，在另一个终端验证接口。

~~~sh
curl http://127.0.0.1:8080/api/users/u1
# {"id":"u1"}
~~~

## 日常开发

`nestix dev` 启动后支持热更新，保存代码即可自动重新生成、编译并重启服务。未运行开发服务时，可单独执行 `nestix generate` 更新装配代码。生成文件集中在 Git 忽略的 `.nestix/` 目录中。

使用 `nestix test` 运行应用测试，使用 `nestix build` 构建可执行文件。

## 深入学习

- [应用开发指南](docs/guides/README.md) 按场景选择组件，或沿着[请求生命周期](docs/guides/request-lifecycle.md)定位问题。
- [应用初始化、测试与关闭](docs/guides/application-lifecycle.md) 使用公开 Handler 验证完整 HTTP 请求链，并管理资源生命周期。
- [优雅停机](docs/guides/graceful-shutdown.md) 说明默认信号处理和项目统一管理信号时的 `ListenContext` 入口。

- [上手指南](docs/guides/getting-started.md) 从安装开始，带你新增路由、编写测试并构建应用。
- [24 个独立示例](examples/README.md) 从单个处理方法逐步展开到 [REST API](examples/07-rest-api/README.md) 和[多模块应用](examples/08-shop/README.md)。

## 参与框架开发

在仓库根目录运行以下命令。提交到 `dev` 的 [PR 检查](.github/workflows/pr-checks.yml) 在 Linux 上执行，工具版本见工作流。
仅当整个 PR 只改动根目录的中英文 README、Changelog.md 或 docs/、examples/ 下的 Markdown 文件时，才跳过 Go 检查。

| 命令 | 作用 |
| --- | --- |
| `go test ./...` | 运行根模块所有包的功能测试。只改编译器时可先跑 `go test ./internal/compiler/...`。 |
| `go test -race ./...` | 运行同一批测试，检测执行路径上的数据竞争。修改并发逻辑时优先运行。 |
| `go vet ./...` | 静态检查格式串错误、误复制锁等问题，不执行测试。 |
| `gofmt -l .` | 列出格式不规范的 Go 文件。CI 只检查 Git 跟踪的 Go 文件。 |
| `go mod tidy -diff` | 显示根模块依赖文件需要的改动，不写入文件。 |
| `go mod verify` | 检查下载到本地缓存的模块是否被改动。 |
| `golangci-lint run ./...` | 补充检查未使用代码、无效赋值等问题。 |
| `go build -o nestix ./cmd/nestix` | 构建 CLI，再运行 `./nestix --help` 验证入口。 |

示例各有独立的 `go.mod`，根模块测试不会进入这些目录。修改示例后，进入对应目录直接运行 `nestix dev`，按示例 README 验证请求。

按需运行 `go test -run '^$' -bench=. -benchmem ./...`，跳过普通测试，比较每次操作的耗时、分配字节数和分配次数。基准测试不阻塞 PR。[发布检查](.github/workflows/release.yml) 另用 `govulncheck ./...` 扫描已知漏洞，并在 Linux、macOS 和 Windows 上验证构建和测试。
