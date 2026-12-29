# T52 · HTTP 异常生命周期对照

基线为 Nestix dev@12078b3、Gin 1.12.0、Go 1.27.5，参照端为 Node 24.22.1、NestJS common/core/platform-express 11.2.15、Express 5.2.1。2026-12-29 在 macOS arm64 实测。两端使用同一份 [cases.json](cases.json)，每次只改一个异常位置，串行执行 GET /probe。

从仓库根目录复跑，Go 用例随常规 go test 运行，Node 对照需单独执行。

```sh
GIN_MODE=release go test -race -count=1 -v ./tests/t52
(cd tests/t52 && npm ci --ignore-scripts && npm test)
```

两端逐条输出实际轨迹、状态码、原始响应体和写入计数。Go 的子测试名为注册组/场景/模式，Node 输出 JSON 行。Go 另跑 -race -count=20 通过。以下为两端断言和实测一致的结果。

## 结果

每组注册全局 Filter，再分别测试无局部、控制器和方法同时注册、移除方法保留控制器。下表 L 依次代指 global、method、class。三组均只命中一个匹配的 Filter，未命中时轨迹无层级后缀。普通异常的 409 及响应体由探针的 catch-all Filter 指定，便于辨认命中层级，不代表框架默认错误映射。

| 场景 | 实际轨迹（含 Filter） | HTTP | 原始响应体 |
|---|---|---|---|
| 正常 | middleware guard pre pipe controller post | 200 | `{"code":"ok"}` |
| 中间件抛错，NestJS | middleware global | 409 | `{"code":"global"}` |
| 中间件 panic，Nestix | middleware | 500 | `{"code":"INTERNAL"}` |
| Guard 异常 | middleware guard L | 409 | `{"code":"L"}` |
| Guard 拒绝 | middleware guard L | 403 | `{"code":"L"}` |
| 拦截器前置异常 | middleware guard pre L | 409 | `{"code":"L"}` |
| Pipe 异常 | middleware guard pre pipe L | 409 | `{"code":"L"}` |
| 控制器异常 | middleware guard pre pipe controller L | 409 | `{"code":"L"}` |
| 拦截器后置异常 | middleware guard pre pipe controller post L | 409 | `{"code":"L"}` |
| 控制器写后抛错，NestJS | middleware guard pre pipe controller write L | 202 | `first` |
| 控制器写后失败，Nestix | middleware guard pre pipe controller write | 202 | `first` |

NestJS 每组 9 例，共 27 例。Nestix 每组 15 例，共 45 例。Guard、前置、Pipe、控制器、后置、写后失败均分 error 与 panic 两条路径，轨迹和响应相同。能进入 Filter 时另断言普通错误身份和脱敏的 route.PanicError 类型。Gin HandlerFunc 无 error 返回值，故中间件只测 panic。Guard 拒绝分别用 false 和 403 route.Error。post 特指成功回调，Go 在 Next 返回错误时直接传递，Node 使用 RxJS tap 的 next 回调。

所有场景均在预期位置停止。Nestix 只提交一次响应头并写一次正文，NestJS 只写一次正文并只调用一次 end。已写场景通过测试中间件捕获当前响应对象，模拟下游提前写入，不向业务控制器添加公开参数。

## 实现复核与建议

对照 package-lock.json 锁定的官方 npm 包，以下路径相对 node_modules/@nestjs/core。

- middleware/middleware-module.js 的 createProxy 为模块中间件单独创建异常处理器，router/router-proxy.js 将异常送入它。因此中间件命中全局 Filter，不进入路由局部 Filter。Nestix 的 [外层恢复](../../internal/adapter/gin/errors.go) 直接返回安全 500。保留该边界，依赖全局 Filter 记录异常的应用需单独覆盖中间件。
- router/router-execution-context.js 在拦截器之前执行 Guard，在传给拦截器的 handler 内执行 Pipe 和控制器。Guard 返回 false 时抛 ForbiddenException。router/router-exception-filters.js 反转列表，exceptions/exceptions-handler.js 选首个匹配项。Nestix [编译器](../../internal/compiler/routes.go) 先拼控制器再拼方法，[Gin 适配器](../../internal/adapter/gin/gin.go) 前置全局并逆序匹配。
- NestJS 自定义 Filter 在已发送响应后仍被调用，本探针显式检查 headersSent 才避免重复写入。默认处理逻辑另见 exceptions/base-exception-filter.js。Nestix 在分派前检查 Written()，因此写后失败不会触发 Filter 的日志等副作用。建议保留防重写策略，在写入方记录此类错误。

范围限同步单响应。NestJS 走本机 TCP 和模块中间件，Nestix 用 httptest 直接装配适配器，按编译结果传入局部 Filter 列表。未覆盖代码生成端到端、流式响应、客户端断连或其他适配器。
