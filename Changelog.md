# Nestix 更新日志

## 未发布

- [请求体解析](docs/guides/binding.md#配置-json-上限和无正文接口)按媒体类型处理所有已匹配的 HTTP 方法。空请求无需 Content-Type。JSON 语法和大小在 Guard 前检查，DTO 提取和校验在拦截器的 `next()` 内执行。默认上限 1 MiB，支持 `SetJSONBodyLimit` 和 `SetJSONBodyLimitFor`。

- 支持通过 Go 类型别名或限定名引用[跨包 HTTP 组件](docs/guides/guards.md#跨包组件)。`@UseGuards`、`@UseInterceptors`、`@UsePipes` 和 `@UseFilters` 可在消费模块自动构造未注册的公开非泛型结构体，保留已有可见注册和作用域。缺少短名时提示别名写法，歧义时列出候选类型。

- 改进[跨包依赖注入诊断](docs/guides/di-diagnostics.md)。当消费方自定义的接口仅与提供方实现结构匹配时，生成器提示双方使用提供方或共享包中的同一接口，避免建议反向导入消费包。跨模块仍按导出类型精确匹配。
- 降低 HTTP 执行上下文的快照开销。首个 Guard 运行前保存请求信息，仅在调用 `ExecutionContext.Request()` 时构建独立的请求头映射。每次读取仍使用调用方上下文，隔离 URL 和请求头，且不暴露请求体。
- 降低请求级依赖注入的内存分配。请求结束后清空并复用小型依赖缓存，每次请求仍独立创建作用域，已结束的请求上下文无法访问后续请求的实例。

## v0.3.0

升级时将 CLI、go.mod 中的 Nestix 依赖和 nestix.yaml 中的 cliVersion 同步到 v0.3.0。启动 `nestix dev` 后自动生成并热更新，未启动时可执行 `nestix generate`。

- **源码兼容性**。手写 `route.Route` 的位置字面量会因新增字段而编译失败。请在升级前改用具名字段，例如 `route.Route{Path: path, NewInput: newInput, Invoke: invoke}`，并保留原有组件字段。使用 `route.Of` 的代码无需此项修改。
- 优化大型控制器的代码生成，缩短 single 和 modular 布局的热更新编译时间，保留调试信息。
- 新增[示例 19–24](examples/README.md)，覆盖执行上下文、元数据、自定义注解、Pipe、响应控制和依赖作用域。

- 新增[请求级依赖与瞬态依赖](docs/guides/injection-scopes.md)。支持 RequestScoped、Transient 和请求作用域传播，默认单例仍由 Fx 管理。

- 改进[依赖注入错误诊断](docs/guides/di-diagnostics.md)。生成时定位缺失依赖、可见性、重复注册和循环依赖，多候选按模块标识排序。启动时指出失败的构造函数并保留原始错误链。配置错误继续脱敏，依赖解析规则不变。

- 新增 [HTTP 响应控制](docs/guides/http-response.md)。方法支持 `@HttpCode`、`@Header` 和静态站内 `@Redirect`。POST 默认仍为 200，可逐个接口显式改为 201。204 和 205 不写正文，异常及 JSON 编码失败不写成功头。

- 新增 [Pipes](docs/guides/pipes.md)。支持通过 `GlobalPipe` 和 `@UsePipes` 注入请求转换逻辑，在绑定后、标签校验前原地修改单个 DTO。手写路由中的空 Pipe 会在监听前报错。

- 补充[请求生命周期](docs/guides/request-lifecycle.md)中的上下文传播说明，并在 single、modular 两种布局下并发验证 Guard 拒绝、拦截器短路、panic 和取消时的行为。组件签名和运行时行为保持不变。

- 新增[自定义注解](docs/guides/decorators.md)。通过 `@Decorator` 将布尔键、字符串列表键用于控制器和方法，支持跨包共享。生成策略与手写策略共用 Reflector，同一目标同一键冲突时启动失败。

- 新增[执行上下文与强类型元数据](docs/guides/execution-context.md)。Guard、Interceptor、Controller 和 Filter 可通过 `route.ExecutionFrom(ctx)` 读取请求快照，使用 `route.Reflector` 按控制器和方法查询、覆盖或合并策略。原有组件签名保持不变。旧生成代码缺少目标，使用授权策略前请同步更新 CLI 和依赖、重新生成并检查 `HasHandler()`。

## v0.2.0

本版完善 HTTP 请求处理流程，并支持跨模块共享配置和依赖。升级时将 CLI 和项目中的 Nestix 依赖同步更新到 v0.2.0，直接运行 `nestix dev`。现有项目可保留原来的生成布局。

- 优化默认 `single` 布局的代码生成。连续路由的 Guard、拦截器和过滤器配置相同时，在启动时批量装配，减少重复源码和热更新编译开销。

- 新增 [HTTP 异常过滤器](docs/guides/filters.md)。支持 `@UseFilters`、`App.UseGlobalFilters` 和模块注入的 `nestix.GlobalFilter`。未命中的普通错误继续使用 `SetErrorMapper` 和默认响应。

- 新增[动态模块](docs/guides/dynamic-modules.md)。通过 Global 共享显式导出的依赖，支持第三方模块使用 ForRoot 和 ForRootAsync 注册值或强类型工厂。

- 新增[拦截器](docs/guides/interceptors.md)。支持模块注入的 `nestix.GlobalInterceptor`、控制器和方法 `@UseInterceptors`、应用 `App.UseGlobalInterceptors`，兼容 `App.UseInterceptors` 和 `App.UseInterceptorsFor`。在 Guard 放行后包裹参数绑定、校验和控制器调用，可转换结果、传播错误或短路。重复调用 `next()` 只执行一次绑定、校验和业务调用。
- 新增 [Guard](docs/guides/guards.md)。同包局部 Guard 支持免注册和字段注入。通过 `nestix.GlobalGuard` 注册由模块注入依赖的全局 Guard，或用 `App.UseGlobalGuards` 传入实例（兼容 `UseGuards`）。通过 `@UseGuards` 按全局、控制器、方法顺序检查请求，拒绝时跳过绑定。Shop 演示独立会话、Bearer 与 CSRF 防护。
- 新增[应用配置](docs/guides/app-config.md)。根模块通过 `appconfig.ForRoot[T]()` 注册一次，各模块直接注入 `*T`。支持嵌套结构体和 .env，环境变量优先。保留 `Load` 和 `Lookup`。配置错误在监听前返回，不输出配置值。
- 新增[全局和单路由中间件](docs/guides/middleware.md)。使用 `App.Use` 和 `App.UseFor` 注册 Gin 处理函数，可在绑定前短路请求。
- 新增[混合参数绑定](docs/guides/binding.md)。通过 `query` 标签接收查询参数，支持基础类型、指针与切片。所有来源绑定后统一校验一次。同一字段同时声明有效的 `query` 和 `uri` 会导致生成失败。
- 新增 [App.SetErrorMapper](docs/guides/errors.md)，可按应用将业务错误转换为 HTTP 状态和公开错误码。保留原有 `route.Error` 响应格式，统一处理绑定失败、控制器错误、序列化失败和请求链 panic。
- [显式 Provider 构造函数](examples/15-provider-errors/README.md) 支持返回 `(T, error)`。初始化失败时应用在监听前退出，可从 `App.Listen` 返回值追溯原始错误。

## v0.1.2

- 优化路由冲突检查，保留原有错误提示和源码位置。
- 新增可选的按模块分包生成。在 `nestix.yaml` 中设置 `generate.layout: modular` 即可启用。默认仍为 `single`，现有项目无需修改。两种布局可双向切换，生成时增加项目锁和失败恢复。
- 优化开发服务热更新。大型项目可对比两种布局的实际耗时，小项目建议保留默认配置。

[配置参考](https://github.com/1111mp/nestix/blob/v0.1.2/docs/guides/configuration.md) · [性能验证](https://github.com/1111mp/nestix/blob/v0.1.2/docs/v0.1.2.md) · [完整变更](https://github.com/1111mp/nestix/compare/v0.1.1...v0.1.2)

## v0.1.1

新增 nestix new 项目创建命令，优化 CLI 彩色输出、开发服务启动日志和 HTTP 访问日志。

### What's Changed
* ci: 拆分 PR 和发布检查，清理过期报告 by @1111mp in https://github.com/1111mp/nestix/pull/1
* fix: 开发日志按行显示模块 by @1111mp in https://github.com/1111mp/nestix/pull/2
* fix(ci): preserve UTF-8 route logs in Windows platform checks by @1111mp in https://github.com/1111mp/nestix/pull/4
* ci: validate dev releases and fast-forward main at the verified SHA by @1111mp in https://github.com/1111mp/nestix/pull/5
* chore(release): v0.1.1 by @1111mp in https://github.com/1111mp/nestix/pull/6
* fix(ci): satisfy main protection with dev push release checks by @1111mp in https://github.com/1111mp/nestix/pull/7
* chore(release): v0.1.1 by @1111mp in https://github.com/1111mp/nestix/pull/8


**Full Changelog**: https://github.com/1111mp/nestix/compare/v0.1.0...v0.1.1

## v0.1.0

Nestix 首个框架版本，基于 Gin 和 Fx，提供显式模块导入导出、自动发现、字段注入、注解路由与集中生成。CLI 支持项目和模块创建、开发监听、测试与构建。

### 安装（Go 1.26.4+）
```sh
go install github.com/1111mp/nestix/cmd/nestix@v0.1.0
nestix new shop
cd shop
nestix dev
```

[上手指南](https://github.com/1111mp/nestix/blob/v0.1.0/docs/guides/getting-started.md) · [八个示例](https://github.com/1111mp/nestix/tree/v0.1.0/examples) · [五平台 CI](https://github.com/1111mp/nestix/actions/runs/51928070134)

增量分析无法确定影响范围时回退全量，开发模式仍会重新编译并重启。默认使用事件监听，可显式指定 `--watch=poll`。短时回归未覆盖长期内存稳定性。本次通过 Go 模块分发，采用 MIT 许可。
