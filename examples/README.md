# gin-app 示例 · Examples

每个目录都是独立的 Go 模块。按顺序学习，或直接进入感兴趣的目录。示例只用内存，无需数据库、Redis 或其他服务。

| 示例 | 重点 | 先读这里 |
| --- | --- | --- |
| [01 · Hello World](01-hello-world/README.md) | 启动、全局前缀 | [main.go](01-hello-world/main.go) |
| [02 · Controller](02-controller/README.md) | 注解路由和路径参数 | [controller.go](02-controller/controller.go) |
| [03 · Provider](03-provider/README.md) | 发现并调用服务 | [service.go](03-provider/service.go) |
| [04 · Dependency injection](04-dependency-injection/README.md) | 字段注入与手写构造混用 | [app.module.go](04-dependency-injection/app.module.go) |
| [05 · Module](05-module/README.md) | 把业务移入独立包 | [app.module.go](05-module/app.module.go) |
| [06 · Multiple modules](06-multi-module/README.md) | 导出接口、直接导入与测试替身 | [names](06-multi-module/internal/names/module.go) |
| [07 · REST API](07-rest-api/README.md) | 内存任务 CRUD、JSON 校验、错误响应 | [controller.go](07-rest-api/controller.go) |
| [08 · Shop](08-shop/README.md) | 用户查询与订单模块联调 | [orders](08-shop/internal/orders/controller.go) |

## 本地预览 · Local preview

macOS / Linux 需要 Go 1.26.4+、Python 3.10+、Make、POSIX shell 和 curl。首次可能需要下载第三方依赖。仓库中的 v0.0.0-t07 仅用于本地预览。请使用同一提交构建的 CLI 与缓存，不要从公共代理安装这个版本。

From the repository root, install the unpublished CLI in a **new** directory outside the repository. Ignore the printed scaffolding steps for a new project. The eight examples are ready to run.

~~~sh
repo="$PWD"
preview="$HOME/ginapp-examples"
make try TRY_DIR="$preview" &&
cd "$preview/shop" &&
. ../activate &&
cd "$repo"
~~~

以上命令只需执行一次，跳过 make try 输出的创建业务模块步骤。若预览目录已存在，换一个新目录。后续新终端从仓库根目录执行同一段命令，省略 make try 那一行。更新框架源码后使用新的预览目录。

~~~sh
cd examples/01-hello-world
ginapp dev
~~~

另开终端请求接口。Stop with Ctrl+C before switching examples. All examples use port 8080.

~~~sh
curl -i http://127.0.0.1:8080/api/hello/world
# 200 "Hello, World!"
~~~

在已激活的终端按 Ctrl+C 后执行 `ginapp test` 和 `ginapp build`。可执行文件为 `bin/<目录名>`。切换时执行 `cd ../02-controller`，再按该目录的 README 操作。生成目录 .ginapp 和 bin 不入库。

## 回归验证

在仓库根目录用新的终端运行 `make examples`。脚本在临时目录安装一次 CLI，逐例测试、构建并验证 dev 和独立程序的 HTTP 响应及退出清理。修改框架生产源码后，用 `./tests/shop.sh --refresh` 刷新预览校验和，审查差异后复跑。详见[上手指南](../docs/guides/getting-started.md)和[发布清单](../docs/release.md)。
