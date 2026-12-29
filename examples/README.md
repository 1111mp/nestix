# Nestix 示例 · Examples

想把代码用到自己的项目中，请从[开发指南](../docs/guides/README.md)选择功能，每章都标明了需要复制的文件和注册位置。

每个目录都是独立的 Go 模块。按顺序学习，或直接进入感兴趣的目录。示例只用内存，无需数据库、Redis 或其他服务。

| 示例 | 重点 | 先读这里 |
| --- | --- | --- |
| [01 · Hello World](01-hello-world/README.md) | 显式注册控制器、启动、全局前缀 | [main.go](01-hello-world/main.go) |
| [02 · Controller](02-controller/README.md) | 注解路由和路径参数 | [controller.go](02-controller/controller.go) |
| [03 · Provider](03-provider/README.md) | 显式注册并调用服务 | [service.go](03-provider/service.go) |
| [04 · Dependency injection](04-dependency-injection/README.md) | 服务之间的字段注入 | [app.module.go](04-dependency-injection/app.module.go) |
| [05 · Module](05-module/README.md) | 模块内自动发现、显式导入 | [app.module.go](05-module/app.module.go) |
| [06 · Multiple modules](06-multi-module/README.md) | 导出接口、直接导入与测试替身 | [names](06-multi-module/internal/names/module.go) |
| [07 · REST API](07-rest-api/README.md) | 内存任务 CRUD、JSON 校验、错误响应 | [controller.go](07-rest-api/controller.go) |
| [08 · Shop](08-shop/README.md) | 用户查询、订单鉴权与跨模块注入 | [orders](08-shop/internal/orders/secure.go) |

## 按功能动手

在仓库根目录运行 `python3 examples/run.py 09-middleware`，再按对应教程发请求。脚本在临时目录准备匹配的 CLI，退出时清理副本。macOS / Linux 需 Go 1.26.4+、Python 3.10+ 和 curl。要连续切换多个示例，可用下方的本地预览一次准备全部项目。

| 示例 | 目标 | 指南 |
| --- | --- | --- |
| [09-middleware](09-middleware/README.md) | 只让预览请求通过 | [逐步教程](../docs/guides/middleware.md) |
| [10-guards](10-guards/README.md) | 保护一个接口 | [逐步教程](../docs/guides/guards.md) |
| [11-binding](11-binding/README.md) | 检查 JSON 请求体 | [逐步教程](../docs/guides/binding.md) |
| [12-interceptors](12-interceptors/README.md) | 统一成功响应 | [逐步教程](../docs/guides/interceptors.md) |
| [13-errors](13-errors/README.md) | 把业务错误转换为 404 | [逐步教程](../docs/guides/errors.md) |
| [14-app-config](14-app-config/README.md) | 根模块注册一次，两个模块共享配置 | [逐步教程](../docs/guides/app-config.md) |
| [15-provider-errors](15-provider-errors/README.md) | 让初始化失败阻止启动 | [逐步教程](../docs/guides/provider-errors.md) |
| [16-request-lifecycle](16-request-lifecycle/README.md) | 定位请求在哪一步停止 | [逐步教程](../docs/guides/request-lifecycle.md) |
| [17-dynamic-modules](17-dynamic-modules/README.md) | 编写并注入全局客户端 | [逐步教程](../docs/guides/dynamic-modules.md) |
| [18-filters](18-filters/README.md) | 处理订单冲突和未知异常 | [逐步教程](../docs/guides/filters.md) |
| [19-execution-context](19-execution-context/README.md) | 读取请求快照 | [逐步教程](../docs/guides/execution-context.md) |
| [20-metadata](20-metadata/README.md) | 用方法策略覆盖控制器策略 | [逐步教程](../docs/guides/metadata.md) |
| [21-decorators](21-decorators/README.md) | 声明布尔注解 | [逐步教程](../docs/guides/decorators.md) |
| [22-pipes](22-pipes/README.md) | 清理输入再校验 | [逐步教程](../docs/guides/pipes.md) |
| [23-http-response](23-http-response/README.md) | 创建资源并返回 201 | [逐步教程](../docs/guides/http-response.md) |
| [24-injection-scopes](24-injection-scopes/README.md) | 验证请求复用和瞬态隔离 | [逐步教程](../docs/guides/injection-scopes.md) |

## 先跑单测 · Unit tests

在仓库根目录打开新终端，使用 Go 1.26.4+，无需安装 CLI。首次运行需能下载第三方依赖。

~~~sh
cd examples/01-hello-world
go test ./...
~~~

[go.work](go.work) 只在 examples 下生效，把框架依赖指向当前检出源码。每个示例保留自己的 go.mod 和 go.sum。若全局禁用了工作区，可执行 `GOWORK=auto go test ./...`。普通单测直接调用业务方法，不验证装配或 HTTP。单独复制示例目录会失去工作区，使用当前源码时请保留仓库结构。

## 本地预览 · Local preview

macOS / Linux 需要 Go 1.26.4+、Python 3.10+、Make、POSIX shell 和 curl。首次可能需要下载第三方依赖。以下命令将示例复制到独立目录，使用本次构建的 CLI 和模块校验值，保留仓库中的源码不变。

From the repository root, install the CLI built from local source in a **new** directory outside the repository. Ignore the printed scaffolding steps for a new project. The examples are ready to run.

~~~sh
repo="$PWD"
preview="$HOME/nestix-examples"
make try TRY_DIR="$preview" &&
cd "$preview/shop" &&
. ../activate &&
mkdir "$preview/examples" && (
set -e
for dir in "$repo"/examples/[0-9][0-9]-*; do
  cp -R "$dir" "$preview/examples/"
  cp go.sum "$preview/examples/${dir##*/}/go.sum"
done
) && cd "$preview"
~~~

`activate` 在当前终端设置 `GOWORK=off`，CLI 用配套的版本缓存执行预检和生成。以上命令只需执行一次，跳过 make try 输出的创建业务模块步骤。若预览目录已存在，换一个新目录。后续新终端可执行 `cd ~/nestix-examples/shop && . ../activate && cd ..`。更新框架源码后使用新的预览目录。

~~~sh
cd examples/01-hello-world
nestix dev
~~~

另开终端请求接口。Stop with Ctrl+C before switching examples. All examples use port 8080.

~~~sh
curl -i http://127.0.0.1:8080/api/hello/world
# 200 "Hello, World!"
~~~

`nestix dev` 会自动生成代码、编译、启动服务并监听变更。保存源码后，dev 会按需更新装配、重新编译，成功后重启服务。等启动成功再重试请求，无需另跑生成命令。若构建失败，仍在运行的旧服务会继续返回旧结果。修正后保存即可重试。

只想检查装配或诊断时，无需启动服务。在示例副本根目录运行 `nestix generate`，成功后查看 `.nestix/generated/assembly.go`。如果 dev 正在运行，先按 Ctrl+C 停止。

需要运行测试时用 `nestix test`，需要独立可执行文件时用 `nestix build`。可执行文件为 `bin/<目录名>`。切换时执行 `cd ../02-controller`，再按该目录的 README 操作。生成目录 .nestix 和 bin 不入库。

## 回归验证

在仓库根目录用新的终端运行 `make examples`。脚本先用工作区跑各模块单测，再关闭工作区，在临时目录安装一次 CLI，逐例直接启动 dev 并验证 HTTP，再测试、构建并验证独立程序及退出清理。本地源码包的校验值只保存在临时副本中。详见[上手指南](../docs/guides/getting-started.md)和[发布清单](../docs/release.md)。
