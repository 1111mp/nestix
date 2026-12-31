# Nestix 示例 · Examples

想把代码用到自己的项目中，请从[开发指南](../docs/guides/README.md)选择功能，每章都标明了需要复制的文件和注册位置。

每个目录都是独立的 Go 模块。按顺序学习，或直接进入感兴趣的目录。示例只用内存，无需数据库、Redis 或其他服务。

在仓库根目录执行以下命令。需要 Go 1.26.4+，并将 Go 安装命令的输出目录加入 PATH。

~~~sh
go install github.com/1111mp/nestix/cmd/nestix@v0.3.0
cd examples/01-hello-world
nestix dev
~~~

看到 Ready 后，另开终端按示例说明发请求。按 Ctrl+C 停止。切换示例只需进入相应目录执行 `nestix dev`。每个示例的 `nestix.yaml` 和 `go.mod` 固定同一个已发布版本，不依赖仓库根目录的框架源码。

## 基础示例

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
