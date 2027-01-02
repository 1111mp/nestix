# HTTP Server 配置

普通项目继续使用 `app.Listen(":8080")`，不需要增加配置。只有需要调整连接超时或请求头限制时，再在入口配置。

## 在入口调整参数

保留已有 `AppModule`，在 `Listen` 前增加配置即可，不需要改成 `ListenContext`：

```go
package main

import (
    "log"
    "time"

    "github.com/1111mp/nestix"
)

func main() {
    app := nestix.New(AppModule)
    app.SetGlobalPrefix("/api")

    options := nestix.DefaultServerOptions()
    options.IdleTimeout = time.Minute // 示例：等待下一次 keep-alive 请求的时限。
    if err := app.SetServerOptions(options); err != nil {
        log.Fatal(err)
    }
    if err := app.Listen(":8080"); err != nil {
        log.Fatal(err)
    }
}
```

`ListenContext` 使用相同配置。参数只在构建自有 HTTP Server 时应用，不进入 Controller、Interceptor 或请求 Scope。

## 默认值与零值

`SetServerOptions` 按值复制并完整替换配置，不进行字段合并。建议从 `DefaultServerOptions()` 开始改；直接传 `ServerOptions{IdleTimeout: time.Minute}` 时，其他字段就是零值，不会保留默认的 5 秒 header 超时。

字段沿用 [net/http.Server](https://pkg.go.dev/net/http#Server) 的语义：

| 字段 | 未配置时的字段值 | 显式零值 | 负值 |
| --- | --- | --- | --- |
| ReadHeaderTimeout | 5 秒 | 使用 ReadTimeout；后者也未启用时不设超时 | 不设 header 超时 |
| ReadTimeout | 0 | 不设整个请求的读取超时 | 不设读取超时 |
| WriteTimeout | 0 | 不设响应写出超时 | 不设写出超时 |
| IdleTimeout | 0 | 使用 ReadTimeout；后者也未启用时不设超时 | 不设 idle 超时 |
| MaxHeaderBytes | 0 | 使用 http.DefaultMaxHeaderBytes | 配置错误 |

因此 `ServerOptions{}` 是显式选择 Go 的零值配置，不等于恢复 Nestix 默认配置。要恢复默认值，传 `DefaultServerOptions()`。不能简单认为所有零值都表示禁用，例如设置 ReadTimeout 后，零值 IdleTimeout 会继承它。

## 配置的生命周期

在 `Init` 或 `Listen` 开始前设置。设置失败不会改变此前配置；调用方之后修改传入的 options 变量，也不会改变应用。初始化开始时冻结配置，之后调用返回可由 `errors.Is(err, nestix.ErrConfigurationFrozen)` 判断的错误。`Close` 后同样不能修改。

配置只包含值字段，不暴露可变的底层 Server、Handler、BaseContext 或关闭 hooks。启动/停止预算不由这组参数调整，停止预算可通过 `SetStopTimeout` 单独设置；`App.Close(ctx)` 的 context 仍只限制当前调用者等待，共享清理使用独立停止预算。参见[优雅停机](graceful-shutdown.md)。

## 超时不等于业务 deadline

ReadHeaderTimeout 控制请求头读取；ReadTimeout 包含正文读取。WriteTimeout 限制响应写出，不会在超时那一刻强制终止 Controller，也不自动产生 504 响应。上传和长响应需要按实际使用方式选择参数，不应统一套一个很短的读写超时。

这些限制由 net/http 执行。请求头过大或读取失败可能发生在进入 Handler 之前，不保证经过 Nestix Filter 或返回框架 JSON 格式。响应已经提交后的写失败也不能重写为另一份错误 JSON。

需要业务执行到期后返回 408，并通过 context 通知 Controller/Service 取消时，另行使用 [`SetRequestTimeout` 和 `SetRequestTimeoutFor`](request-timeout.md)。它们适用于自有和外部 HTTP Server，不会替代正文读取和响应写出时限。

MaxHeaderBytes 限制请求行和 headers，不限制正文；JSON/form 正文限制仍使用 [SetBodyLimit](binding.md)。

## 外部 HTTP Server

使用 `Init` 和 `Handler` 接入已有服务时，由外部所有者配置其 `http.Server`。Nestix 的 ServerOptions 不会改写外部 Server；外部 Server 仍须先排空，再调用 `App.Close`。示例见[接入已有 HTTP 服务](application-lifecycle.md#接入已有-http-服务)。

---

[指南目录](README.md) · [优雅停机](graceful-shutdown.md)
