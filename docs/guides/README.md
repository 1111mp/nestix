# 应用开发指南

第一次写 Nestix 应用？从[安装与创建项目](getting-started.md#安装与创建项目)开始，用 `go install` 安装 CLI，再创建项目。跟着教程完成 `GET /api/users/u1`，预期得到 `{"id":"u1"}`。练习仓库中的代码时，按[示例索引](../../examples/README.md)准备与源码匹配的 CLI 和示例副本，在各示例根目录直接执行 `nestix dev`。示例共用 8080 端口，请一次启动一个。

## 从入口到业务方法

1. [入口](../../examples/01-hello-world/main.go)用 `nestix.New(AppModule)` 创建应用，在 `Listen` 前设置前缀并注册请求处理逻辑。
2. [控制器](../../examples/02-controller/controller.go)把 HTTP 方法和路径关联到 Go 方法。遇到 404，检查模块的 Controllers、方法注解和请求 URL 中的全局前缀。
3. [Provider](../../examples/04-dependency-injection/README.md)提供业务依赖。构造函数可以返回 `(T, error)`。初始化失败会阻止监听，先检查启动错误，再排查端口。
4. [模块](../../examples/06-multi-module/README.md)限定依赖可见性。找不到跨模块依赖时，检查提供方是否导出接口、使用方是否直接导入提供方。只在根模块同时导入两者无法共享依赖。

与 [NestJS Modules](https://docs.nestjs.com/modules) 对照时，从 Go 模块声明中的 Providers、Controllers、Imports 和 Exports 入手。Nestix 用 Go 类型和注释声明路由。运行中的 `nestix dev` 会在保存后自动重新生成并热更新，未运行 dev 时可单独执行 `nestix generate`，它不会启动服务。

## 按需求选择组件

| 需求 | Nestix 指南 | 可运行示例 |
| --- | --- | --- |
| 读取并校验环境变量 | [应用配置](app-config.md) | [04 · 配置失败](../../examples/04-dependency-injection/README.md) |
| 写响应头、记录请求耗时 | [中间件](middleware.md) | [02 · 请求头](../../examples/02-controller/README.md) |
| 判断身份与权限 | [Guard](guards.md) | [08 · 订单权限](../../examples/08-shop/README.md) |
| 解析 JSON、查询和路径参数 | [绑定与校验](binding.md) | [07 · 预览修改](../../examples/07-rest-api/README.md) |
| 包装控制器结果 | [拦截器](interceptors.md) | [02 · 响应包装](../../examples/02-controller/README.md) |
| 将领域错误映射到 HTTP | [异常处理](errors.md) | [07 · 任务不存在](../../examples/07-rest-api/README.md) |

多个组件一起使用时，按[请求生命周期](request-lifecycle.md)检查执行顺序。
