# 用 Nestix 创建第一个 API

接入 users 后，直接运行 `nestix dev`。它会自动生成代码、编译、启动服务并监听文件变化。只有需要独立可执行文件时才用 `nestix build`。

首次使用请按顺序完成[安装与创建项目](#安装与创建项目) → [接入 users](#显式接入-users) → [新增接口](#新增一个-get-接口) → [测试与交付](#测试与交付)。想直接运行两个模块，可从[商城示例](../../examples/08-shop/README.md)开始。两条路径各用一个新目录，默认都监听 8080，请一次只运行一个服务。

## 你将构建什么

本教程会创建一个用户查询接口。请求 `GET /api/users/u1` 时，控制器读取路径参数，调用服务，返回 `{"id":"u1"}`。

- **控制器（Controller）** 定义请求路径和响应。先看[路径参数示例](../../examples/02-controller/README.md)。
- **服务（Provider）** 处理业务逻辑。通过[字段注入](../../examples/04-dependency-injection/README.md)让控制器使用服务。
- **模块（Module）** 决定哪些依赖可以共享。参见[跨模块示例](../../examples/06-multi-module/README.md)。

想先看最小项目，可以直接打开 [Hello World](../../examples/01-hello-world/README.md)。下面从零创建带有 users 模块的 shop。

## 安装与创建项目

使用 Go 1.26.4 或更高版本，确保 Go 的可执行文件安装目录（默认为 `$GOPATH/bin`）已加入 `PATH`。在存放项目的目录中安装 Nestix CLI、创建应用并生成用户模块。

~~~sh
go install github.com/1111mp/nestix/cmd/nestix@v0.3.0
nestix new shop
cd shop
nestix g module users
~~~

从 v0.1.1 起，项目名可用单个连字符分隔各段，例如 `nestix new nestix-app`。目录和 Go 模块路径都会保留 `nestix-app`，入口包仍为 `main`。进入项目后可直接执行 `nestix dev`，空项目尚未注册路由，请求返回 404 属于正常现象。下文仍以 shop 为例。

在项目外也能用 `nestix --help` 查看命令，或用 `nestix help g module`、`nestix dev --help` 查看具体用法。查看帮助不会生成文件或启动应用。

v0.1.1 的根帮助提供快速上手步骤，子命令帮助提供可复制的示例。注意区分两个命令：

- `nestix g module users` 创建业务源码，在输出中提示实际导入路径和注册位置。若已启动 dev，在另一个终端进入项目目录再执行。
- `nestix generate` 根据已有代码更新 `.nestix/` 中的装配文件。开发时 `nestix dev` 会自动完成这一步。

`new` 以目录名作为 Go 模块路径，写入 main.go、app.module.go、nestix.yaml、.gitignore、go.mod 和 go.sum。若使用自有模块路径，先运行 `go mod edit -module=example.com/shop`，同步调整下文的导入路径。CLI、nestix.yaml 的 cliVersion 和 go.mod 最终选中的框架版本须一致。

`g module users` 创建 internal/users 下的 module.go、service.go、controller.go 和 controller_test.go。名称以小写英文字母开头，后续可用小写字母、数字和下划线，避开 Go 关键字和保留目录。项目或模块目录已存在时命令会退出，保留手写修改。示例数据仅在内存中。

## 显式接入 users

在刚生成 users 的 shop 目录，将 app.module.go 全文改为以下内容。未导入的模块不会注册路由。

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

保存后，在 shop 根目录直接启动。无需先运行测试、生成或构建命令。

~~~sh
nestix dev
~~~

等到终端显示 `[Ready]` 后，另开终端测试。main.go 中的全局前缀 /api、控制器的 @Controller /users 和方法的 @GET /:id 共同决定请求路径。

~~~sh
curl -i http://127.0.0.1:8080/api/users/u1       # 200 {"id":"u1"}
curl -i http://127.0.0.1:8080/api/users/missing  # 404 {"code":"USER_NOT_FOUND"}
curl -i http://127.0.0.1:8080/users/u1           # 404
~~~

将 `internal/users/controller.go` 的 `@Controller /users` 改为 `@Controller /members`，保存并等终端显示下一次 `[Ready]`。此时 `curl -i http://127.0.0.1:8080/api/members/u1` 应返回 200，原路径返回 404。改回 /users 再保存，确认原路径恢复。

## 新增一个 GET 接口

保持 dev 运行。在 `internal/users/self.go` 新建以下文件，用固定用户 u1 演示静态路径。它复用模板的 Get 方法和错误处理，不涉及身份认证。

```go
package users

import "context"

// @GET /self
func (c *Controller) Self(ctx context.Context, _ struct{}) (User, error) {
    return c.Get(ctx, getInput{ID: "u1"})
}
```

保存后等下一条 `[Ready]`，请求静态路径。若仍由 `/:id` 处理，self 会被当成用户 ID 并返回 404。

~~~sh
curl -i http://127.0.0.1:8080/api/users/self  # 200 {"id":"u1"}
~~~

支持 `@GET`、`@POST`、`@PUT`、`@DELETE`。同一路径可按不同方法注册。注解紧贴导出方法，参数为 context.Context 和结构体，返回结果及 error。模板的 [getInput](../../examples/08-shop/internal/users/controller.go) 用 `uri:"id"` 绑定 `/:id`，用 `binding:"required"` 校验必填。方法和控制器路径都以 / 开头。

输入 DTO 存在显式有效的 json 标签时才读取 JSON 正文，与 HTTP 方法无关。要求 Content-Type 为 application/json，正文默认为不超过 1 MiB 的 JSON 对象，可在 Listen 前通过 app.SetBodyLimit(10 << 20) 调整。显式 form 标签支持 URL 编码表单；同时声明两种格式时按 Content-Type 选择。没有 JSON 或 form 声明则保留正文供自行处理。先绑定正文、显式查询和路径字段，再执行 Pipes，按缓存计划执行标签校验，最后调用顶层 DTO 的 Validate() error（如有）。没有标签规则时跳过标签校验。查询和路径字段建议加 `json:"-"`。媒体类型错误返回 415，超限返回 413，格式和标签校验错误返回 400；自定义 Validate 返回的错误遵循[错误处理](errors.md)。成功时默认返回 200 和 JSON。完整请求见[任务 CRUD 示例](../../examples/07-rest-api/README.md)。

## 热更新与失败恢复

默认使用系统文件事件监听变更，连续保存合并 150 ms。Windows 从项目根目录递归监听，允许开发时移动或替换子目录。若共享目录收不到事件，可显式运行 `nestix dev --watch=poll`，每秒扫描一次。监听器遇到无法恢复的错误会报告原因并清理退出，不会自动改用轮询。

两种监听模式都在首次启动时全量分析。之后，如果只改了以 `Service` 或 `Controller` 结尾的类型的方法体，且不涉及装配和诊断，dev 会复用上次生成的装配代码。每轮仍会检查版本并运行 `go build`。例如，把 Service 返回的字符串改成新值，无需重新扫描依赖图。

修改路由、共享 DTO、模块 Imports/Exports、接口或注入字段时，如果 Go 包导入集合和构建条件保持不变，dev 会尝试只更新受影响的路由和依赖匹配。每次仍会检查全局冲突、重排装配顺序、完整生成并编译应用。修改框架模块的 Imports 与增删 Go 的 import 声明有区别，后者可能需要重新加载包信息。

增删文件、改变构建配置、上次有错误或警告、产物失效等情况会触发全量分析。启用 Go 工作区、本地 replace 或自定义 GOFLAGS 时不复用。变更监听范围外的资源或工具链后请重启 dev。

从 v0.1.1 起，首次启动会列出入口引用的模块和实际注册的路由。共享模块只出现一次。以下为示例输出。

```text
[11:43:00] [Dev] Compiling · watch fsnotify
[11:43:01] [Modules] AppModule
[11:43:01] [Modules] users.Module
[11:43:01] [Routes] GET /api/users/:id → users.Controller.Get
[11:43:01] [Ready] http://localhost:8080 (bound [::]:8080) · 2 modules · 1 route · 1.2s
[11:43:05] [HTTP] GET /api/users/:id 200 248µs
[11:44:00] [Dev] File changed. Recompiling...
[11:44:01] [Ready] Restarted http://localhost:8080 (bound [::]:8080) · 856ms
```

`[Ready]` 表示端口已绑定，耗时从本轮编译开始计算。通配监听时可用 localhost 访问，括号中保留真实绑定地址。使用动态端口时以最新一行的地址为准。热更新只重列与上次成功启动相比有变化的清单。

未设置 `GIN_MODE` 时，`nestix dev` 保留 Gin 的 debug 模式，`gin.IsDebugging()` 返回 true。默认隐藏 Nestix 引擎的模式提醒、重复路由和包含原始 URL 的自动重定向调试行。其他警告、其他 Gin 引擎和应用输出照常显示。

需要完整原生日志时，在启动前设置 `GIN_MODE=debug`。显式 `release` 和 `test` 也会原样保留。自定义 Gin 回调优先，请在启动并发任务前配置。原生调试日志（尤其是重定向）、其他引擎或自定义回调可能输出路径和查询串，分享日志前请检查。

Nestix 的 `[HTTP]` 访问日志仅在 `nestix dev` 中启用，写入标准错误。它记录方法、路由模板、状态码和耗时。未匹配的路径和自动重定向显示为 `<unmatched>`。不记录路径参数值、查询串、请求头或正文。

状态行使用本地时间。从 v0.1.1 起，帮助页标题加粗，命令用青色，参数用黄色。CLI 日志用青色表示进度、绿色表示成功、黄色表示提醒、红色表示失败。颜色只用于提示，纯文本保留相同信息。

标准输出和标准错误分别检测终端。管道或重定向只关闭对应流的颜色。设置非空的 `NO_COLOR`（如 `NO_COLOR=1`）或 `TERM=dumb` 可关闭两者的颜色。`new`、`g module` 和 `generate` 的成功提示写入标准输出，`test`、`build` 的成功提示和开发状态、诊断写入标准错误。应用和 Go 子进程的输出原样透传。

例如，声明一个没有函数体的函数再修复，终端可能显示以下内容。

```text
[11:45:01] [Dev] File changed. Recompiling...
# shop
./main.go:17:6: missing function body
[11:45:02] [Error] Compilation failed.
[11:45:02] [Warning] Previous application is still running.
[11:45:02] [Dev] Watching for file changes.
[11:46:01] [Dev] File changed. Recompiling...
[11:46:03] [Ready] Recovered http://127.0.0.1:8080 · 1.35s
```

试着把 self.go 的 `c.Get` 改成 `c.NoSuchMethod` 并保存。等报错后再请求 /api/users/self，然后改回并保存。

- 若旧进程仍在，构建失败时显示 `Previous application is still running.`，请求仍返回旧结果。首编失败或旧进程已退出时显示 `not listening`。两者都会提示 `Watching for file changes.`。
- 修复后，等新进程确认端口监听并显示 `[Ready] Recovered`，再用 curl 验证实际响应。该提示只确认监听成功，不检查业务健康。
- `dev` 首启和每轮更新只执行一次应用 `go build`。生成文件发布成功且源码未再次变化后，先停止旧服务，再启动本轮校验构建的二进制。重启期间请求可能失败，使用 `:0` 时端口可能变化。
- 端口冲突、启动异常或超时后，终端显示 `not listening`，CLI 继续监听。修复并保存即可重试。默认等待绑定端口 32 秒，可用 `nestix dev --ready-timeout=10s` 调整。

开发模式下应用的标准输入用于退出通知。按 Ctrl+C 停止后再调试、运行测试或启动独立产物。

## 模块内自动发现

新模板在模块变量正上方单独写一行 `// @Discover`。CLI 从根模块沿 Imports 进入可达模块，只扫描该模块所在包当前参与构建的 Go 文件。子包不会递归扫描，测试文件、被构建条件排除的文件和未接入的模块不参与发现。同包声明多个模块时，移除 `@Discover` 并显式注册各自的 Providers 和 Controllers。

以 users 为例，以下是三个文件中的关键声明，省略了接口和方法。保留模板的 Get 和 `@GET` 注解。

```go
// @Discover
var Module = nestix.Module{
    Exports: []any{nestix.Export[Lookup]()},
}

// @Provider
type Service struct{}

// @Controller /users
type Controller struct {
    Service *Service `inject:""`
}
```

自动构造类型须为本包导出的非泛型具名结构体，提供指针实例。只有直接声明、具名且导出的字段支持 `inject:""`，未标记字段保留零值。

### 显式跨模块依赖

在[双模块商城](../../examples/08-shop/README.md)中，users 导出 Lookup，orders 通过控制器字段消费它。以下摘自 orders 的 module.go 和 controller.go，省略了包名、导入及方法。

```go
// @Discover
var Module = nestix.Module{
    Imports: []nestix.Module{users.Module},
}

// @Controller /orders
type Controller struct {
    Users users.Lookup `inject:""`
}
```

[根模块](../../examples/08-shop/app.module.go)同时接入两个模块只保证它们可达。orders 还必须在自己的 Imports 中直接声明 users.Module，并使用 users.Exports 公开的接口。Go 的包导入不会自动开放依赖。示例的模块路径是 `shop.test/store`，若沿用默认项目名，Go 导入请写 `shop/internal/users`。

### 何时使用构造函数

只需给字段赋值时，使用 `inject:""`。如果服务需要校验配置、初始化私有字段或设置非零默认值，可以在 `Providers` 中显式注册构造函数。此时不要再为同一个服务添加 `@Provider`，否则会重复注册。

显式 Provider 构造函数可以返回 `T` 或 `(T, error)`。只有第一个结果参与依赖注入。第二个结果必须是内置 `error` 或它的类型别名。控制器构造函数仍只返回一个值。自动构造方式保持不变。

构造失败时，应用不会启动 HTTP 监听，也不会调用依赖该服务的构造函数。可在入口用 `errors.Is` 或 `errors.As` 检查 `App.Listen` 返回的错误。启动错误不经过 HTTP 错误映射器，避免在错误中写入密钥等敏感信息。

参见[服务之间的字段注入](../../examples/04-dependency-injection/README.md)。运行 `nestix dev` 时，保存后等热更新成功即可。未启动 dev 时，可单独运行 `nestix generate`。默认布局下，两种方式都能在 `.nestix/generated/assembly.go` 中查看装配结果。

## 常见诊断

先读第一条 Go 错误或框架标出的文件和行号，再按依赖链和 `hint:` 修改源码。停止 dev 后可在项目根目录用 `nestix generate` 单独复查。

| 现象 | 检查与修复 |
| --- | --- |
| 版本不一致 | 先用 `nestix --version` 确认当前命令，再用 `go version -m "$(command -v nestix)"` 查看 CLI，用 `go list -m github.com/1111mp/nestix` 查看框架，核对 nestix.yaml。若首启预检失败，修正后重新启动 dev。 |
| missing provider | 核对字段类型、本包注册及直接 Imports。跨模块改用对方 Exports 中的接口。 |
| ambiguous providers | 查看候选位置，只保留一个匹配实现，或让接口更具体。 |
| dependency cycle / initialization cycle | 沿报错链移除反向依赖。模块相互引用时可把共享服务提取到第三个模块。 |
| duplicate registration | 检查同一类型的注解和显式注册，去掉重复项。 |
| GET … conflicts with GET … | 比较两个位置的完整路径。修改前缀或方法路径，同一层共享的路径参数要同名，完整路径仍需不同。 |
| 请求 404 | 核对 /api 前缀、根模块 Imports 和最近一次监听成功的地址。若返回 USER_NOT_FOUND，说明已命中 users 方法，请用 u1 测试。 |

### 启动前的源码警告

`nestix dev` 会在启动应用前输出 `文件:行:列: warning:` 和修改建议。也可用 `nestix generate`、`nestix test` 或 `nestix build` 复查。警告不阻止编译或启动，也不会自动修改注册、注入或请求处理逻辑。

| 提示 | 如何处理 |
| --- | --- |
| `in Providers has route` | 类型有合法的 Controller 和 HTTP 注解。若要对外提供接口，将它从 Providers 移到 Controllers。 |
| `did you mean inject:""?` | 例如把 `injcet:""` 改为 `inject:""`。只提示自动构造中有可见依赖的具名导出字段，跳过手写构造。 |
| `binding rule` | 例如把 `requried` 改为 `required`。仅检查接近常用内置规则的拼写。若是自定义规则，请确认启动时已注册。 |
| `matches no path parameter` | 例如路径是 `/:id`，将 `uri:"other"` 改为 `uri:"id"` 或移除不用的标签。共享 DTO 在任一路径匹配即可。 |

检查覆盖已加载的业务源码和请求 DTO 的直接导出字段。编译器的规则拼写提示可能识别外部 validator 注册并跳过相关警告，但这不代表请求校验器支持这些注册。请求的自定义约束应使用 DTO 的 Validate 方法。无法确定注册名或全局前缀时，分别跳过规则或路径推断。外部包或间接调用可能无法识别，请保留 HTTP 测试。

## 用 Delve 调试单测

可选。使用默认模块名 shop，在项目目录运行。Delve 安装到临时工具目录，Go 编译测试程序时关闭优化和内联。这里调试模板单测，不需要启动 dev。

~~~sh
debug_tools="$(mktemp -d)"
GOBIN="$debug_tools" go install github.com/go-delve/delve/cmd/dlv@v1.28.0
mkdir -p bin
go test -c -gcflags='all=-N -l' -o bin/users.test ./internal/users
"$debug_tools/dlv" exec ./bin/users.test
~~~

在 Delve 提示符逐行输入，确认 TestGet 命中 controller.go 的 Get 方法后退出。商城示例请把 shop/internal 改为 shop.test/store/internal。

~~~text
break shop/internal/users.(*Controller).Get
continue
exit
~~~

## 测试与交付

开发时可随时单独运行测试。

~~~sh
nestix test
~~~

需要交付时，运行以下命令构建并启动独立程序。先按 Ctrl+C 停止开发服务，避免端口冲突。Windows 下用 `.\bin\shop.exe` 启动，替换 exe 前先停止它。

~~~sh
nestix build
./bin/shop
~~~

在另一个终端重复前面的 curl 请求，确认独立产物返回相同结果。按 Ctrl+C 停止。

dev、test 和 build 都先检查版本并生成装配，可独立从干净检出运行。`nestix generate` 可单独校验和生成。原生 Go 测试和编译只检查普通源码，CI 应运行上述 CLI 测试、构建并对产物发起 HTTP 请求。部署只需复制 bin/shop。提交源码、测试、go.mod、go.sum、nestix.yaml 和 .gitignore，忽略 /.nestix/ 与 /bin/。可删除 .nestix 后重新生成。

`go run .` 兼容启动需要 PATH 中有同版 CLI，init 和 main 可能执行两次。入口只声明配置，将资源初始化和清理放入应用生命周期。不要用原生 `go build .` 交付启动器。

## 选择生成布局

默认使用单文件生成。业务模块分布在多个 Go 包时，可以试用分包生成，比较修改一个模块后服务重新就绪的耗时。参见 [nestix.yaml 配置参考](configuration.md)，了解如何启用、验证和切回默认布局。

---

[指南目录](README.md) · 下一篇 [控制器](controllers.md)
