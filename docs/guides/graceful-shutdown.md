# 优雅停机

使用 Nestix 自己启动 HTTP 服务时，`Listen` 和 `ListenContext` 都会在退出前执行关闭流程。区别是由谁提供关闭通知。

| 场景 | 入口 |
| --- | --- |
| 普通 HTTP 应用，由 Nestix 处理系统信号 | `app.Listen(":8080")` |
| 项目已有统一的信号处理或服务协调器 | `app.ListenContext(ctx, ":8080")` |
| 将 Handler 挂到已有 HTTP Server | 外部 Server 先排空，再调用 `app.Close(ctx)` |

## 默认入口

已有项目保留自己的 `AppModule`，入口可以继续这样写：

```go
package main

import (
    "log"

    "github.com/1111mp/nestix"
)

func main() {
    app := nestix.New(AppModule)
    app.SetGlobalPrefix("/api")
    if err := app.Listen(":8080"); err != nil {
        log.Fatal(err)
    }
}
```

`Listen` 接收 interrupt（Ctrl+C）和 SIGTERM，随后停止监听、关闭空闲连接，并等待活跃请求完成。正常排空后执行框架已注册的资源停止 hooks，完成后才返回。无需再注册相同的信号处理，也无需在返回后重复调用 `Close`。

## 项目已经统一管理关闭信号

将原入口的 `Listen` 改成 `ListenContext`，传入项目所有者控制的 context。下面展示由入口统一创建信号 context 的写法，`AppModule` 沿用已有声明：

```go
package main

import (
    "context"
    "log"
    "os"
    "os/signal"
    "syscall"

    "github.com/1111mp/nestix"
)

func main() {
    if err := run(); err != nil {
        log.Fatal(err)
    }
}

func run() error {
    ctx, stop := signal.NotifyContext(
        context.Background(),
        os.Interrupt,
        syscall.SIGTERM,
    )
    defer stop()

    app := nestix.New(AppModule)
    app.SetGlobalPrefix("/api")
    return app.ListenContext(ctx, ":8080")
}
```

如果项目已经有这样的 context，直接传入即可，不必再次调用 `signal.NotifyContext`。项目所有者也可以主动取消它，触发相同的关闭流程。单纯的正常取消不作为服务错误返回；启动、服务或关闭失败仍需检查返回的 error。

`ListenContext` 自身不额外注册系统信号处理。它会等待停机完成再返回，入口必须等待这个返回；如果为了协调多个服务而放到 goroutine 中，也要收集其结果后才能退出进程。

## 关闭通知与关闭预算

传给 `ListenContext` 的 ctx 控制何时开始关闭，不是排空阶段的时间预算。它被取消后，框架使用独立的应用停止预算继续清理，不会把已经取消的 ctx 直接用于 `http.Server.Shutdown`。

`App.Close(ctx)` 的 ctx 则限制当前调用者等待关闭的时间。等待超时后，共享清理仍会继续；这也不等于修改应用停止预算。当前公开 App API 没有单独设置停止预算的选项。

排空阶段超时后，框架取消自有服务的请求 context、强制关闭自有连接，随后在剩余预算内尽力执行已注册的资源清理，并返回错误。关闭连接不保证业务 Handler 已退出；耗时业务应响应请求 ctx 的取消。WebSocket 等被接管连接需要持有者单独关闭。

## 业务资源与外部 HTTP Server

当前框架不会自动发现并执行任意 Provider 的 `Close()`。业务显式持有的数据库池、文件、后台任务等，仍由业务所有者管理；正常情况下应在 HTTP 排空后清理。可以把这些清理安排在 `run` 中，使其在 `ListenContext` 返回后、`run` 返回前执行。超时强制关闭时，需按业务策略处理可能尚未退出的工作。

如果使用 `Init` 和 `Handler` 接入外部 Server，外部所有者先调用该 Server 的 `Shutdown`。成功排空后再调用 `App.Close`；外部请求不会自动关联 Nestix 的应用取消。直接调用 Handler 的测试也要先等待 `ServeHTTP` 返回。具体示例见[接入已有 HTTP 服务](application-lifecycle.md#接入已有-http-服务)。

---

[指南目录](README.md) · [初始化、测试与关闭](application-lifecycle.md)
