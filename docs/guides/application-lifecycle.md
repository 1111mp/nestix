# 应用初始化、HTTP 测试与关闭

日常启动仍使用 `Listen`。需要测试完整 HTTP 请求链，或把 Nestix 接入已有 HTTP 服务时，可以分别初始化、取得 Handler 和关闭应用。CLI 与运行库需使用同一支持这些 API 的版本。

## 日常开发

已有入口无需增加初始化步骤：

```go
app := nestix.New(AppModule)
app.SetGlobalPrefix("/api")
if err := app.Listen(":8080"); err != nil {
    log.Fatal(err)
}
```

`Listen` 完成初始化、监听和关闭，并响应 interrupt/SIGTERM。如果取消信号由调用方管理，使用 `app.ListenContext(ctx, ":8080")`；该方法在 ctx 取消、显式 Close 或服务失败后执行关闭流程。

完整入口和项目统一管理信号的写法见[优雅停机](graceful-shutdown.md)，其中说明了关闭通知、排空预算和业务资源清理的区别。

Controller、Provider、Module 和 `nestix dev` 的用法保持不变。

## 不监听端口，测试完整请求链

例如项目的 `main.go`：

```go
package main

import (
    "context"
    "log"

    "github.com/1111mp/nestix"
)

// @Controller /hello
type Controller struct{}

// @GET /world
func (*Controller) Hello(context.Context, struct{}) (string, error) {
    return "Hello, World!", nil
}

var AppModule = nestix.Module{Controllers: []any{Controller{}}}

func main() {
    app := nestix.New(AppModule)
    app.SetGlobalPrefix("/api")
    if err := app.Listen(":8080"); err != nil {
        log.Fatal(err)
    }
}
```

在同一个项目添加 `main_test.go`：

```go
package main

import (
    "context"
    "net/http/httptest"
    "testing"
    "time"

    "github.com/1111mp/nestix"
)

func TestHelloHTTP(t *testing.T) {
    app := nestix.New(AppModule)
    app.SetGlobalPrefix("/api")
    t.Cleanup(func() {
        ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
        defer cancel()
        if err := app.Close(ctx); err != nil {
            t.Error(err)
        }
    })
    if err := app.Init(t.Context()); err != nil {
        t.Fatal(err)
    }
    handler, err := app.Handler()
    if err != nil {
        t.Fatal(err)
    }

    response := httptest.NewRecorder()
    request := httptest.NewRequestWithContext(t.Context(), "GET", "/api/hello/world", nil)
    handler.ServeHTTP(response, request)
    if response.Code != 200 || response.Body.String() != `"Hello, World!"` {
        t.Fatalf("response: %d %s", response.Code, response.Body)
    }
}
```

在项目目录运行 `nestix test`。CLI 会为测试装配生成模块图；直接 `go test` 而没有对应的生成 overlay 可能报告缺少 assembly。`Init` 本身不会重新启动进程或调用 CLI 补生成。

该请求经过实际 middleware、Guard、Interceptor、绑定、校验、Controller 和响应处理。测试依赖仍来自已声明模块；本接口不提供任意 Provider override。

清理使用独立的 context：`t.Context()` 在测试清理前会被取消，不应作为等待资源关闭的预算。

## API 与状态

| 操作 | 行为 |
| --- | --- |
| `New(module)` | 记录应用声明，不运行构造器和启动 hooks。 |
| `Init(ctx)` | 构造依赖、检查路由、启动资源，不监听端口；成功后可重复调用。 |
| `Handler()` | 初始化成功后返回 HTTP Handler。未完成初始化返回 `ErrNotInitialized`；初始化失败返回原错误链。 |
| `Listen(addr)` / `ListenContext(ctx, addr)` | 可复用已经成功 Init 的图；每个 App 最多监听一次。 |
| `Close(ctx)` | 排空自有 HTTP server、停止已注册资源；并发和重复调用共享同一次清理。 |

初始化开始后配置被冻结。`SetGlobalPrefix`、`SetConfigLookup`、middleware/Guard/Filter/Interceptor 注册等配置方法保持原签名，冻结后继续修改会 panic。请把配置放在 Init/Listen 之前。`SetServerOptions` 和 `SetStopTimeout` 为可失败入口，冻结后返回 `ErrConfigurationFrozen`；用法见 [HTTP Server 配置](http-server.md)和[停止预算](graceful-shutdown.md#调整停止预算)。

`Handler()` 和 `Init()` 在关闭后返回 `ErrClosed`，可用 `errors.Is` 判断。此前取得的 Handler 不会被撤销，也不保证自动返回 503；调用方必须在关闭前停止使用并等待所有直接调用结束。已经开始的初始化失败会保留，不重跑构造器；失败或关闭后创建新的 App。

## 取消、回滚与关闭

第一次 Init 的 context 控制启动；其他并发调用者的 context 只控制自身等待，不会触发新的初始化或取消首次尝试。Init 成功后，取消启动 context 不会自动关闭应用，应用所有者需调用 Close 或进入 Listen 的服务流程。

关闭与初始化交错时，会取消启动并等待回滚，不再开启监听端口。启动 hooks 使用派生 context，成功启动的资源保留独立的回滚预算。构造器和 hooks 必须配合其生命周期；Go 无法强制中止忽略取消的业务工作。

Close 的 ctx 限制当前调用者的等待。等待取消后，已经开始的共享清理仍按应用关闭预算继续；需要确认完成时，可以用新的有效 context 再次 Close 等待同一次结果。正常关闭使用 `http.Server.Shutdown` 停止监听、关闭空闲连接、等待活跃请求完成，再停止已注册资源。框架不对每个请求额外计数。关闭预算中保留一部分时间用于资源清理；排空超时后取消自有请求 context、强制关闭自有连接并返回错误，然后在剩余预算内尽力执行资源清理。这不保证业务 Handler 已退出，忽略取消的代码可能仍然执行。

Close 执行框架已注册的生命周期清理，不会自动发现并调用任意 Provider 的 `Close` 方法。当前 Module API 没有通用业务 hook 注册入口；构造器打开的数据库池、文件等仍需由业务所有者显式管理。

构造器及生命周期 hooks 不得同步等待自身 App.Close。使用 hook 提供的 context 调用 Close 会得到明确错误，避免等待自己的完成。其他同步自重入方式同样不受支持，应由外部所有者协调。

请求处理中需要触发停机时，同样交给外部所有者协调，避免当前请求同步等待自己排空。WebSocket 等被接管连接不由 `http.Server.Shutdown` 等待，需要持有者单独协调关闭。

## 接入已有 HTTP 服务

Init 后将 Handler 挂到已有 mux。嵌入方仍拥有外部 HTTP server 和 listener，应先停止外部接收并排空，再调用 App.Close。

Nestix 不额外跟踪外部 Handler 调用，也不为它们关联应用取消；原请求 context 的值、截止时间和取消语义由外部 Server 或调用方提供。`App.Close` 不会代替外部所有者关闭 listener 或等待这些调用。

取得 Handler 后可按以下顺序协调关闭：

```go
server := &http.Server{Addr: ":8080", Handler: handler}
// 启动 server 并由应用所有者处理信号；关闭时：
ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
defer cancel()
if err := server.Shutdown(ctx); err != nil {
    // 尚未正常排空，按业务策略处理超时和强制关闭。
    // server.Close() 关闭连接也不保证业务代码已经退出。
    return err
}
return app.Close(ctx)
```

这里展示的是返回 error 的关闭函数片段；外部 Server 的启动错误也应由所有者处理。测试直接调用 `ServeHTTP` 时，应等待其返回；并发测试需先等待所有请求 goroutine 结束，再调用 Close。

每个 App 独立构造当前生成图的实例和路由。业务用 Value 等方式主动共享的对象仍共享；同进程任意更换 root 图不属于该接口的能力。

---

[指南目录](README.md) · [请求生命周期](request-lifecycle.md) · [依赖注入作用域](injection-scopes.md)
