# Nestix 示例 · Examples

每个目录都是独立的 Go 模块。按顺序学习，或直接进入感兴趣的目录。示例只用内存，无需数据库、Redis 或其他服务。

| 示例 | 重点 | 先读这里 |
| --- | --- | --- |
| [01 · Hello World](01-hello-world/README.md) | 显式注册控制器、启动、全局前缀 | [main.go](01-hello-world/main.go) |
| [02 · Controller](02-controller/README.md) | 注解路由和路径参数 | [controller.go](02-controller/controller.go) |
| [03 · Provider](03-provider/README.md) | 显式注册并调用服务 | [service.go](03-provider/service.go) |
| [04 · Dependency injection](04-dependency-injection/README.md) | 字段注入与手写构造混用 | [app.module.go](04-dependency-injection/app.module.go) |
| [05 · Module](05-module/README.md) | 模块内自动发现、显式导入 | [app.module.go](05-module/app.module.go) |
| [06 · Multiple modules](06-multi-module/README.md) | 导出接口、直接导入与测试替身 | [names](06-multi-module/internal/names/module.go) |
| [07 · REST API](07-rest-api/README.md) | 内存任务 CRUD、JSON 校验、错误响应 | [controller.go](07-rest-api/controller.go) |
| [08 · Shop](08-shop/README.md) | 用户查询与订单模块联调 | [orders](08-shop/internal/orders/controller.go) |

## 先跑单测 · Unit tests

在仓库根目录打开新终端，使用 Go 1.26.4+，无需安装 CLI。首次运行需能下载第三方依赖。

~~~sh
cd examples/01-hello-world
go test ./...
~~~

[go.work](go.work) 只在 examples 下生效，把未发布的框架版本指向当前检出源码。每个示例保留自己的 go.mod 和 go.sum。若全局禁用了工作区，可执行 `GOWORK=auto go test ./...`。普通单测直接调用业务方法，不验证装配或 HTTP。单独复制示例目录会失去工作区，发布前请保留仓库结构。

## 本地预览 · Local preview

macOS / Linux 需要 Go 1.26.4+、Python 3.10+、Make、POSIX shell 和 curl。首次可能需要下载第三方依赖。示例面向尚未发布的 v0.1.0。以下命令将示例复制到独立目录，使用本次构建的 CLI 和模块校验值，保留仓库中的源码不变。

From the repository root, install the unpublished CLI in a **new** directory outside the repository. Ignore the printed scaffolding steps for a new project. The eight examples are ready to run.

~~~sh
repo="$PWD"
preview="$HOME/nestix-examples"
make try TRY_DIR="$preview" &&
cd "$preview/shop" &&
. ../activate &&
mkdir "$preview/examples" && (
set -e
for dir in "$repo"/examples/0*-*; do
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
