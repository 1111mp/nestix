# 业务请求超时

接口超过预算时，客户端需要收到完整超时响应，而不是继续等待 Controller。使用 `SetRequestTimeout` 设置默认预算，用 `SetRequestTimeoutFor` 覆盖某条路由。

## 在启动前配置

```go
app := nestix.New(AppModule)
app.SetGlobalPrefix("/api")

if err := app.SetRequestTimeout(2 * time.Second); err != nil {
    log.Fatal(err)
}
if err := app.SetRequestTimeoutFor("GET", "/orders/:id", 5*time.Second); err != nil {
    log.Fatal(err)
}
if err := app.SetRequestTimeoutFor("GET", "/health", 0); err != nil {
    log.Fatal(err)
}
if err := app.Listen(":8080"); err != nil {
    log.Fatal(err)
}
```

示例需导入 `log`、`time` 和 `github.com/1111mp/nestix`。路由必须已经声明；这里按 HTTP 方法和完整路径模板匹配，不包含全局前缀。因此 `/orders/:id` 匹配实际请求 `/api/orders/42`。

- 默认不启用超时。全局零值禁用默认预算，路由零值豁免全局预算。
- 路由配置覆盖全局配置，与两个 setter 的调用顺序无关；同一个 setter 重复设置时最后一次生效。
- 负数返回错误并保留此前配置。不存在的路由在 Init/Listen 时失败，包括配置为零的路由。
- Init/Listen 开始或 Close 后配置冻结，setter 返回 `nestix.ErrConfigurationFrozen`。
- 通过 `Handler()` 接入外部 HTTP Server 时同样生效；404、自动重定向和被 Middleware 提前响应的请求不进入业务超时执行。

## 超时后业务如何处理

超时时框架返回 HTTP 408，正文为 `{"code":"REQUEST_TIMEOUT"}`，关闭业务 context 的 Done，`ctx.Err()` 为 `context.DeadlineExceeded`。业务不需要自己写超时响应，也不应自行启动 goroutine 调用 Next。

将 Controller/Service 收到的 ctx 继续传给数据库、HTTP 客户端和其他支持取消的操作。自己执行循环或等待时检查它：

```go
func waitForResult(ctx context.Context, result <-chan string) (string, error) {
    select {
    case value := <-result:
        return value, nil
    case <-ctx.Done():
        // 在这里处理业务清理；defer 仍会在本函数退出时执行。
        return "", ctx.Err()
    }
}
```

忽略取消的业务可以继续运行；客户端仍会收到超时响应。业务最终返回的结果和错误不会再写响应，panic 会被恢复并记录故障日志。超时不能撤销已提交的事务或已经产生的副作用，业务仍需处理事务、幂等和清理。

实际父级 deadline 更早时沿用较早期限，也返回 408。客户端取消产生 `context.Canceled`，框架结束等待，不生成业务超时 JSON。业务自己返回 `context.DeadlineExceeded` 或某个 Interceptor 的较短 deadline 到期，但框架请求预算尚未到期时，仍走原有 Filter/mapper，不凭错误名称自动转换成 408。

## 预算和执行边界

预算从匹配 endpoint 进入时开始，包含 Scope 创建、Guard、Interceptor、Pipe、校验和 Controller，保留原有执行顺序及惰性构造。Interceptor 的 `next()`、`next(ctx)`、同步执行、至多一次调用和错误/panic 重放规则不变。

以下操作不被业务超时强制中断：

- Gin Middleware 的前置/后置代码。
- 框架绑定时的正文网络读取。网络读取请同时配置 `ServerOptions.ReadTimeout`；正文大小仍由 `SetBodyLimit` 控制。
- 正常业务结果交回 HTTP goroutine 后的 Filter、mapper、响应编码和网络写出。写出时限由 `ServerOptions.WriteTimeout` 控制。

到期后，框架不等待仍在运行的业务就提交超时响应。调度和网络发送仍可能产生延迟；如果此时正在正文读取中，要等读取返回后才能完成超时响应。该 API 用于普通 DTO/JSON 请求响应，不适用于 Streaming。

## 请求和 Scope 的所有权

启用超时的请求使用独立业务执行。`ExecutionContext.Request()` 提供请求快照，包含独立的 Header、URL 等请求数据，context 带有该请求的 deadline。快照不是原始 HTTP request 的同一指针；其变化不会写回 Middleware 的请求。

超时路由使用框架 DTO 绑定读取正文，不直接读取或替换 `ExecutionContext.Request().Body`；业务侧的该字段为 `http.NoBody`。这样业务在响应结束后不会继续读取连接上的正文。未启用超时的路由保持原有 request 身份及正文访问行为。

请求 Scope 在业务运行期间保持有效。正常完成时覆盖 Filter 和响应编码；超时后随业务退出释放，不会因 HTTP 响应结束就提前清空。业务自己的后台 goroutine 仍必须在所属业务调用退出前协调完成，不得保留 Next 或并行使用请求级 resolver。

框架生成的 408 不进入 Filter/mapper，避免与尚未结束的请求级组件并发运行。普通业务错误保持原有异常策略。

## 停机与开销

Close 沿用 net/http 的 HTTP 排空流程，再停止应用资源，**不等待已经提前结束 HTTP 请求、但仍在运行的业务**。数据库等共享资源可能先于这些业务退出而关闭；业务自行响应 ctx 取消并处理清理，框架不延长其资源生命周期。请求 Scope 仍随业务退出释放，Scope 有效不代表其中引用的共享资源仍可用。

外部 Server 的所有者仍须先停止并排空 HTTP，再调用 App.Close。超时配置不增加业务执行计数、关闭标记、登记互斥锁或独立停机等待，也不为旧 Handler 增加关闭后返回 503 的保证；不要在 Close 后继续使用之前取得的 Handler。

仅启用超时的路由增加业务 goroutine、context/定时器、请求快照和结果通知成本，不使用通用响应 Writer 缓冲。无正文输入的 URI/query 绑定直接在业务执行内使用快照，不进行绑定往返；JSON/form 正文仍交回 HTTP goroutine 读取。绑定与完成结果共享通知通道，正文回复通道仅在需要时分配。

未启用或被路由零值豁免时仍使用原同步处理路径。立即响应不会限制后台业务数量，持续忽略取消仍可能累积 goroutine 和内存。

---

[HTTP Server 配置](http-server.md) · [拦截器](interceptors.md) · [优雅停机](graceful-shutdown.md)
