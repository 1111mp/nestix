# 用 Nestix 创建第一个 API

首次使用请按顺序完成[本地安装](#本地体验未发布版本) → [接入 users](#显式接入-users) → [新增接口](#新增一个-get-接口) → [测试与交付](#测试与交付)。想直接运行两个模块，可从[商城示例](../../examples/08-shop/README.md)开始。两条路径各用一个新目录，默认都监听 8080，请一次只运行一个服务。

## 从旧预览版迁移到 Nestix

更名前的报告保留当时的命令、路径和测量结果。新 CLI 只读取 `nestix.yaml`，不会自动迁移旧项目。

1. 停止旧的开发进程，保留原项目、CLI 和缓存以便回退。未发布期间，按下节用 `make try` 创建独立环境，再将业务代码和测试迁入新项目。保留新项目的 `go.mod`、`go.sum` 和配置，按需补齐业务依赖。
2. 将业务代码中的 `github.com/1111mp/gin-app` 及其子包路径改为 `github.com/1111mp/nestix` 对应路径，将默认包引用 `ginapp.` 改为 `nestix.`。保留 Gin 自身的导入。检查应用模块名、根模块注册和启动参数。
3. 如果在发布后原地升级，将 `ginapp.yaml` 改名为 `nestix.yaml`，移除旧模块的 require 和 replace，按下文安装同版本的框架和 CLI 并同步 `cliVersion`。脚本和 CI 改用 `nestix`，将 `/.nestix/` 加入 `.gitignore`。不要将旧的 `.ginapp/` 复制到新目录。
4. 在对应环境执行 `go mod tidy`、`nestix test`、`nestix build`，启动产物核对原有接口。若需回退，恢复原项目及配套 CLI。

## 本地体验未发布版本

Windows 用户可跳到下方 PowerShell 流程。macOS 和 Linux 准备 Go 1.26.4 或更高版本、Make、Python 3 和 POSIX shell。首次下载第三方依赖可能需要联网。还需 curl 和本机回环网络。本文使用 Go 1.27.5。详见 [T11 实测记录](../reports/T11.md)，macOS arm64 和 Linux arm64 容器已命中 Delve 断点，Intel Mac 与 Linux amd64 仅在转译下跑通开发流程，原生调试待验证。

在框架仓库根目录运行一次。

~~~sh
make try
~~~

`make try` 通过本地代理安装当前源码快照（v0.0.0-t07），并代你执行 `nestix new shop`，默认创建 `~/nestix-try/shop`。CLI 和模块缓存放在 shop 外。项目不使用 replace，不依赖框架仓库路径。请保留整个体验目录。已有目录（包括符号链接）会被拒绝，安装失败也不会自动删除已写入的文件。如需体验更新后的框架，指定仓库外的新路径，例如 `make try TRY_DIR="$HOME/nestix-try-2"`。

每次打开新终端先执行下面两行。若指定了其他目录，按命令输出调整路径。环境设置只影响当前终端及其子进程，关闭终端即可退出，不改全局 Go 配置。

~~~sh
cd "$HOME/nestix-try/shop"
. ../activate
~~~

首次进入时执行 `nestix g module users`，然后跳到[显式接入 users](#显式接入-users)。已生成模块可直接继续编辑。若只想跑一次自动验收，可在框架仓库执行 `make shop`，它使用临时目录，另需 Git、zip、第三方模块下载缓存和本机回环网络。

## Windows PowerShell 本地体验（实验性）

准备 Go 1.26.4+ 和 Python 3.10+，在框架仓库根目录打开 PowerShell。无需 WSL、Make 或系统 zip。以下命令尚待 Windows 原生实测，Windows amd64 仅交叉编译通过，详见 [T11](../reports/T11.md)。

~~~powershell
$root = Join-Path $HOME 'nestix-windows-try'
python -B .\scripts\platform_check.py --create "$root"
if ($LASTEXITCODE -ne 0) { throw '创建失败，请检查输出，已有目录不会被覆盖' }
~~~

新终端从这里继续。已有项目请保留整个体验目录，换框架快照时使用新目录。

~~~powershell
$root = Join-Path $HOME 'nestix-windows-try'
$env:GOWORK = 'off'
$env:GOMODCACHE = Join-Path $root 'cache'
$env:Path = (Join-Path $root 'tools') + ';' + $env:Path
Set-Location (Join-Path $root 'shop')
nestix g module users  # 只在第一次执行
~~~

按下文接入 users，保存为 UTF-8，然后逐条执行。每次启动后用第二个终端运行 `Invoke-RestMethod http://127.0.0.1:8080/api/users/u1`，应返回 id 为 u1。按 Ctrl+C 退出后再启动下一项。

~~~powershell
nestix dev
nestix test
nestix build
.\bin\shop.exe
go run .
~~~

Windows 和 Unix 下均由应用直接监听端口。替换正在运行的 exe 前请先停止它。

## 从已发布版本安装和创建

**仅适用于已发布的版本**。当前开发快照请用上面的本地流程，不要向公共代理请求 v0.0.0-t07。以下步骤与本地体验二选一。在新终端、框架仓库外打开一个空目录。使用可访问该版本的 Go 模块代理，把环境变量 VERSION 设为代理中已有的精确版本。项目要求 Go 1.26.4 或更高版本。

~~~sh
export GOWORK=off
export GOBIN="$(pwd)/tools"
mkdir -p "$GOBIN"
export PATH="$GOBIN:$PATH"
go install "github.com/1111mp/nestix/cmd/nestix@${VERSION:?请先设置固定版本}"
nestix --version
nestix new shop
cd shop
nestix g module users
~~~

完成后继续[显式接入 users](#显式接入-users)。在项目外也能用 `nestix --help` 查看命令，或用 `nestix help g module`、`nestix dev --help` 查看具体用法。查看帮助不会生成文件或启动应用。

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

~~~sh
gofmt -w app.module.go
go test ./...
go build ./...
nestix dev
~~~

等到终端显示 `Application running at` 后，另开终端测试。main.go 中的全局前缀 /api、控制器的 @Controller /users 和方法的 @GET /:id 共同决定请求路径。

~~~sh
curl -i http://127.0.0.1:8080/api/users/u1       # 200 {"id":"u1"}
curl -i http://127.0.0.1:8080/api/users/missing  # 404 {"code":"USER_NOT_FOUND"}
curl -i http://127.0.0.1:8080/users/u1           # 404
~~~

将 `internal/users/controller.go` 的 `@Controller /users` 改为 `@Controller /members`，保存并等终端显示下一次 `Application running at`。此时 `curl -i http://127.0.0.1:8080/api/members/u1` 应返回 200，原路径返回 404。改回 /users 再保存，确认原路径恢复。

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

保存后等下一条 `Application running at`，请求静态路径。若仍由 `/:id` 处理，self 会被当成用户 ID 并返回 404。

~~~sh
curl -i http://127.0.0.1:8080/api/users/self  # 200 {"id":"u1"}
~~~

支持 `@GET`、`@POST`、`@PUT`、`@DELETE`。同一路径可按不同方法注册。注解紧贴导出方法，参数为 context.Context 和结构体，返回结果及 error。模板的 [getInput](../../examples/08-shop/internal/users/controller.go) 用 `uri:"id"` 绑定 `/:id`，用 `binding:"required"` 校验必填。方法和控制器路径都以 / 开头。

POST 和 PUT 要求 Content-Type 为 application/json，正文为不超过 1 MiB 的 JSON 对象。先解码正文，再绑定路径参数并校验 DTO。路径字段建议加 `json:"-"`。媒体类型错误返回 415，超限返回 413，格式或校验错误返回 400。GET 和 DELETE 只绑定路径。成功时统一返回 200 和 JSON。完整请求见[任务 CRUD 示例](../../examples/07-rest-api/README.md)。

## 热更新与失败恢复

默认用 fsnotify 监听文件变更，连续保存合并 150 ms。若共享目录收不到事件，可显式运行 `nestix dev --watch=poll`，每秒扫描一次。fsnotify 遇到无法恢复的错误会报告原因并清理退出，不会自动改用轮询。

两种监听模式都在首次启动时全量分析。之后，如果只改了以 `Service` 或 `Controller` 结尾的类型的方法体，且不涉及装配和诊断，dev 会复用上次生成的装配代码。每轮仍会检查版本并运行 `go build`。例如，把 Service 返回的字符串改成新值，无需重新扫描依赖图。

修改路由、共享 DTO、模块 Imports/Exports、接口或注入字段时，如果 Go 包导入集合和构建条件保持不变，dev 会尝试只更新受影响的路由和依赖匹配。每次仍会检查全局冲突、重排装配顺序、完整生成并编译应用。修改框架模块的 Imports 与增删 Go 的 import 声明有区别，后者可能需要重新加载包信息。

增删文件、改变构建配置、上次有错误或警告、产物失效等情况会触发全量分析。启用 Go 工作区、本地 replace 或自定义 GOFLAGS 时不复用。变更监听范围外的资源或工具链后请重启 dev。详见 [T20a-1](../reports/T20a-1.md) 和 [T20a-2/3](../reports/T20a-2-3.md)。

状态行使用本地时间。终端中，灰色表示时间，青色表示编译进度，绿色表示成功，黄色表示提醒，红色表示失败。设置 `NO_COLOR=1` 或重定向标准错误即可获得纯文本状态行。应用自身的日志格式不受影响。

例如，声明一个没有函数体的函数再修复，终端可能显示以下内容。

```text
[11:45:01] File change detected. Recompiling...
# shop
./main.go:17:6: missing function body
[11:45:02] Compilation failed.
[11:45:02] Previous application is still running.
[11:45:02] Watching for file changes.
[11:46:01] File change detected. Recompiling...
[11:46:03] Compilation successful.
[11:46:03] Application recovered at http://127.0.0.1:8080
```

试着把 self.go 的 `c.Get` 改成 `c.NoSuchMethod` 并保存。等报错后再请求 /api/users/self，然后改回并保存。

- 若旧进程仍在，构建失败时显示 `Previous application is still running.`，请求仍返回旧结果。首编失败或旧进程已退出时显示 `not listening`。两者都会提示 `Watching for file changes.`。
- 修复后，等新进程确认端口监听并显示 `Application recovered at`，再用 curl 验证实际响应。该提示只确认监听成功，不检查业务健康。
- `dev` 首启和每轮更新只执行一次应用 `go build`。生成文件发布成功且源码未再次变化后，先停止旧服务，再启动本轮校验构建的二进制。重启期间请求可能失败，使用 `:0` 时端口可能变化。
- 端口冲突、启动异常或超时后，终端显示 `not listening`，CLI 继续监听。修复并保存即可重试。默认等待绑定端口 32 秒，可用 `nestix dev --ready-timeout=10s` 调整。

开发模式下应用的标准输入用于退出通知。按 Ctrl+C 停止后再调试、运行测试或启动独立产物。详见 [开发模式](../reports/T06.md)。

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

### 从手写构造迁移

1. 旧项目默认关闭发现，可继续使用[手写构造示例](../../tests/testdata/legacy/internal/orders/module.go)。示例使用 shop.test/store，复制时调整导入路径。迁移前先检查构造函数的初始化逻辑，私有依赖、配置校验和非零初始值可继续使用手写构造。
2. 对只负责赋值的构造函数，将依赖改为上面的导出字段并更新使用处。先将注册项换成 `Providers: []any{Service{}}` 和 `Controllers: []any{Controller{}}`，用 `nestix test` 检查。单测直接创建 `&Controller{Service: &Service{}}`，将不再被引用的简单构造函数删除。
3. 每个包可单独开启 `@Discover`。给自动服务添加 `@Provider` 并移除对应显式注册，否则会报告两处冲突位置。保留手写服务时只显式注册构造函数。控制器始终保留 `@Controller /路径`，显式注册的控制器只读取路由元数据，可移除自动控制器的显式注册。
4. 保留原有 Imports、Exports 和根模块接入。运行 `nestix generate` 查看 .nestix/generated/assembly.go，再运行下方测试与构建。删除声明后重新生成会清理相应装配。生成失败时先修复报错，旧装配仍会保留。

## 常见诊断

先读第一条 Go 错误或框架标出的文件和行号，再按依赖链和 `hint:` 修改源码。停止 dev 后可在项目根目录用 `nestix generate` 单独复查。

| 现象 | 检查与修复 |
| --- | --- |
| 版本不一致 | 先用 `nestix --version` 确认当前命令，再用 `go version -m "$(command -v nestix)"` 查看 CLI，用 `go list -m github.com/1111mp/nestix` 查看框架，核对 nestix.yaml。体验项目先回到 shop 执行 `. ../activate`，若首启预检失败，修正后重新启动 dev。 |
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

检查覆盖已加载的业务源码和请求 DTO 的直接导出字段。可识别的 validator 自定义注册与别名会被跳过。无法确定注册名或全局前缀时，分别跳过规则或路径推断。外部包或间接调用可能无法识别，请保留 HTTP 测试。

## 用 Delve 调试单测

可选。使用默认模块名 shop，在项目目录运行。Delve 安装到临时工具目录，Go 编译测试程序时关闭优化和内联。这里调试模板单测，不需要启动 dev。

~~~sh
debug_tools="$(mktemp -d)"
GOBIN="$debug_tools" go install github.com/go-delve/delve/cmd/dlv@v1.28.0
mkdir -p bin
go test -c -gcflags='all=-N -l' -o bin/users.test ./internal/users
"$debug_tools/dlv" exec ./bin/users.test
~~~

在 Delve 提示符逐行输入，确认 TestGet 命中 controller.go 的 Get 方法后退出。商城副本请把 shop/internal 改为 shop.test/store/internal。

~~~text
break shop/internal/users.(*Controller).Get
continue
exit
~~~

## 测试与交付

~~~sh
nestix test
nestix build
./bin/shop
~~~

在另一个终端重复前面的 curl 请求，确认独立产物返回相同结果。按 Ctrl+C 停止。

dev、test 和 build 都先检查版本并生成装配，可独立从干净检出运行。`nestix generate` 可单独校验和生成。原生 Go 测试和编译只检查普通源码，CI 应运行上述 CLI 测试、构建并对产物发起 HTTP 请求。部署只需复制 bin/shop。提交源码、测试、go.mod、go.sum、nestix.yaml 和 .gitignore，忽略 /.nestix/ 与 /bin/。可删除 .nestix 后重新生成。

`go run .` 兼容启动需要 PATH 中有同版 CLI，init 和 main 可能执行两次。入口只声明配置，将资源初始化和清理放入应用生命周期。不要用原生 `go build .` 交付启动器。
