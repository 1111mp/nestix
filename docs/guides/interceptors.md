# 拦截器

## 给成功结果套上统一的 data 字段

前端希望拿到 `{"data":"Hello, Ada!"}`，但控制器已经返回字符串。拦截器能在方法执行前后运行代码，并拿到下游的结果和错误。把包装逻辑放在这里，控制器仍然可以直接返回字符串，错误也可以继续走原来的处理流程。

[完整项目](../../examples/12-interceptors/README.md) · [接入已有项目](#接入已有项目)

[直接比较三个接口](#用三个接口看作用范围) · [直接看模块注入](#用模块提供的配置包装响应)

## 怎么选注册方式

先决定**哪些接口要包装**，再决定**谁负责提供格式配置**。只有一个简单函数时，在 main 里注册即可。需要复用模块里的配置或服务时，用带有 Intercept 方法的结构体。

| 写法 | 谁准备依赖 | 哪些结果会被包装 |
|---|---|---|
| `app.UseInterceptorsFor("GET", "/hello/:name", wrap)` | 调用方 | 指定方法和路径模板 |
| `app.UseGlobalInterceptors(wrap)` | 调用方 | 所有匹配的控制器方法 |
| 方法上写 `@UseInterceptors Envelope` | 模块 | 这个方法 |
| 控制器上写相同注解 | 模块 | 这个控制器的全部方法 |
| Providers 中写 `nestix.GlobalInterceptor(Envelope{})` | 声明它的模块 | 所有匹配的控制器方法 |

## 创建练习项目

安装配套 CLI 后，在空目录中创建项目。

~~~sh
nestix new lesson12
cd lesson12
~~~

下面的路径相对于这个新目录。已有文件用整段代码替换，新文件按标题创建。保留脚手架生成的 go.mod、go.sum 和 nestix.yaml。

## 只包装成功的返回值

### 新建 `interceptor.go`

调用 `next()` 时才会执行后续拦截器、绑定校验和控制器。先判断 err，失败就原样交还，避免把错误包装成成功数据。成功时用 map 增加 data 字段，最后由框架统一编码成 JSON。

~~~go
package main

import (
	"context"

	"github.com/1111mp/nestix/route"
)

func wrap(ctx context.Context, next route.Next) (any, error) {
	value, err := next()
	if err != nil {
		return nil, err
	}
	return map[string]any{"data": value}, nil
}
~~~

## 定义接收请求的方法

### 新建 `controller.go`

保持 Hello 返回普通字符串。稍后通过删除一行注册代码，就能看到同一个控制器返回两种不同的 JSON 结构。

~~~go
package main

import (
	"context"
)

// @Controller /hello
type Controller struct{}
type Input struct {
	Name string `uri:"name" binding:"required"`
}

// @GET /:name
func (c *Controller) Hello(_ context.Context, in Input) (string, error) {
	return "Hello, " + in.Name + "!", nil
}
~~~

## 把功能接到应用里

在入口用 UseInterceptorsFor 选择要转换的接口。注册路径是控制器路径和方法路径的组合，客户端请求才包含 /api 和实际姓名。

### 替换 `app.module.go`

~~~go
package main

import (
	"github.com/1111mp/nestix"
)

var AppModule = nestix.Module{
	Controllers: []any{Controller{}},
}
~~~

### 替换 `main.go`

~~~go
package main

import (
	"log"

	"github.com/1111mp/nestix"
)

func main() {
	app := nestix.New(AppModule)
	app.SetGlobalPrefix("/api")
	app.UseInterceptorsFor("GET", "/hello/:name", wrap)
	if err := app.Listen(":8080"); err != nil {
		log.Fatal(err)
	}
}
~~~

## 运行并验证

在项目根目录启动服务。如果上一章还在运行，先在原终端按 Ctrl+C 释放 8080 端口。

~~~sh
nestix dev
~~~

看到 Ready 后保留这个终端，在第二个终端执行以下请求。注释给出预期状态码和正文。

~~~sh
curl -i http://127.0.0.1:8080/api/hello/Ada
# 200 {"data":"Hello, Ada!"}
~~~

## 动手改一次

暂时删除注册行，响应会变回 "Hello, Ada!"。恢复后将 data 改为 result，确认控制器无需改动。

运行中的 `nestix dev` 会在保存源码后自动热更新。未运行 dev 时，可在项目根目录单独执行 `nestix generate` 检查生成结果，它不会启动 HTTP 服务。

## 接入已有项目

复制 `interceptor.go` 到入口所在包。在 Listen 前加 `app.UseInterceptorsFor("GET", "/hello/:name", wrap)`，换成目标方法和不含全局前缀的路径模板。若所有接口都遵循同一种响应格式，改用 `app.UseInterceptors(wrap)`。只选一种，否则结果会嵌套两层 data。

## Next 的使用边界

[route.Next](../../route/interceptor.go) 只在本次调用内同步使用。重复调用会返回同一份结果和错误，下游 panic 时再次调用也会重现 panic。不要用它重试业务、保存在共享变量里或传给后台 goroutine。拦截器可被并发调用，请用局部变量保存本次请求的数据，并将收到的 ctx 传给需要感知取消的操作。

[NestJS Interceptors](https://docs.nestjs.com/interceptors) 用 Observable 处理结果。Nestix 使用 Go 的返回值和 error。绑定或校验失败时，控制器不会执行，错误会从 `next()` 逆序传回。原样返回错误可保留默认的 400、413 或 415 响应。详见[请求生命周期](request-lifecycle.md)。

## 向下游传递 context

`next()` 沿用当前 Interceptor 收到的 ctx；`next(derivedCtx)` 将派生值、deadline 或取消传给后续组件。注册方式不变，函数与实现 `Intercept(context.Context, route.Next)` 的 Provider 都支持。

例如在路由级 Interceptor 中设置业务 deadline：

```go
func deadline(ctx context.Context, next route.Next) (any, error) {
    child, cancel := context.WithTimeout(ctx, time.Second)
    defer cancel()
    return next(child)
}
```

在已有拦截器文件中导入 `time`，再通过 `app.UseInterceptorsFor("GET", "/hello/:name", deadline)` 注册。Controller 和 Service 继续使用接收的 ctx 调用支持取消的数据库或 HTTP 客户端。超时只通知取消，不强制中止业务，也不自动提前返回超时响应。

如果需要到期后立即结束等待并返回完整的 408 响应，使用 [`SetRequestTimeout` 或 `SetRequestTimeoutFor`](request-timeout.md)。它们是框架请求执行配置；上面的普通 Interceptor 示例仍只提供协作式取消。

追踪信息可以用私有 key 传递，后续组件读取同一 key：

```go
type traceKey struct{}

func trace(ctx context.Context, next route.Next) (any, error) {
    return next(context.WithValue(ctx, traceKey{}, "request-trace"))
}
```

实际追踪 SDK 创建 span 时，将其返回的 ctx 传给 next，并在 Interceptor 返回时结束 span。事务同样可以按“开启事务 → 在 ctx 中传递 → 同步调用 next → 根据结果提交或回滚”的顺序包裹，但数据访问层必须明确从该 ctx 取得事务，框架不会自动把所有查询纳入事务。业务自行定义事务 key、提交失败处理和 panic 回滚策略。

例如，已有 `*sql.DB` 时，可以用以下事务包装器（额外导入 `database/sql`）：

```go
type transactionKey struct{}

func transactional(db *sql.DB) route.Interceptor {
    return func(ctx context.Context, next route.Next) (any, error) {
        tx, err := db.BeginTx(ctx, nil)
        if err != nil {
            return nil, err
        }
        defer tx.Rollback() // 成功提交后返回 ErrTxDone；发生 panic 时也会尝试回滚。

        out, err := next(context.WithValue(ctx, transactionKey{}, tx))
        if err != nil {
            return nil, err
        }
        if err := tx.Commit(); err != nil {
            return nil, err
        }
        return out, nil
    }
}
```

在入口注册 `app.UseInterceptorsFor("POST", "/orders", transactional(db))`。Service 使用同一私有 key 从 ctx 取得 `*sql.Tx`，通过它调用 `ExecContext`、`QueryContext` 等方法；如果继续使用原来的 db，查询不会自动加入事务。事务在 Controller 返回后、响应编码前提交，因此响应编码或网络发送失败不能撤销已经提交的事务。

第一次合法调用决定唯一一次下游执行。再次调用 `next()` 或 `next(otherCtx)` 都只重放原结果、error 或 panic，不能切换 context 或重新执行业务。零参数调用继承的是当前层收到的 ctx；上游通过 next 派生的 ctx 会成为下游层的默认值。

`next(nil)`（包括 typed nil）或多个参数返回 `route.ErrInvalidNextContext`，可以用 `errors.Is` 判断。首次执行前，传入 `context.Background()` 或其他请求的 context 也会被拒绝；不要通过它们丢弃请求的取消、Scope 或执行信息。检查不能完全验证自定义 context 的继承关系，必须从收到的 ctx 派生。参数错误不消耗首次执行机会。

已构造的请求级实例不会因后续 ctx 派生而重新构造；只有之后首次解析的工厂能读取新值。原始 HTTP request 的 context 不会被替换。下游失败进入 Filter 时可读取其诊断 context，但 Interceptor 的 defer 已运行，事务、span 或 deadline 此时可能已关闭或取消。

自己构造 `route.Next` 函数的代码需改为 `func(...context.Context) (any, error)`；已有 `next()` 调用和 Interceptor 方法签名保持不变。

## 用三个接口看作用范围

保留 Hello，在 controller.go 末尾追加下面的代码。Ping 和 Hello 在同一个控制器，Live 在另一个控制器。两个新方法都不读取参数，用空结构体 EmptyInput 满足处理方法的输入要求。

~~~go
type EmptyInput struct{}

// @GET /status/ping
func (c *Controller) Ping(_ context.Context, _ EmptyInput) (string, error) {
	return "pong", nil
}

// @Controller /health
type HealthController struct{}

// @GET /live
func (c *HealthController) Live(_ context.Context, _ EmptyInput) (string, error) {
	return "ok", nil
}
~~~

将 app.module.go 的 Controllers 一行替换为

~~~go
Controllers: []any{Controller{}, HealthController{}},
~~~

每换一种写法，等服务重新启动后，按相同顺序请求这三个接口。

~~~sh
curl -i http://127.0.0.1:8080/api/hello/Ada
curl -i http://127.0.0.1:8080/api/hello/status/ping
curl -i http://127.0.0.1:8080/api/health/live
~~~

| 注册位置 | Hello | Ping | Live |
|---|---|---|---|
| 原来的精确路径或 Hello 方法注解 | {"data":"Hello, Ada!"} | "pong" | "ok" |
| Controller 注解 | {"data":"Hello, Ada!"} | {"data":"pong"} | "ok" |
| 任一全局写法 | {"data":"Hello, Ada!"} | {"data":"pong"} | {"data":"ok"} |

### 让现有函数包装所有接口

把 main.go 中的 UseInterceptorsFor 那一行替换为

~~~go
app.UseGlobalInterceptors(wrap)
~~~

现在 Live 也返回带 data 的对象。旧写法 `app.UseInterceptors(wrap)` 效果相同。两行都写会包装两次。

## 用模块提供的配置包装响应

假设返回字段由团队统一配置。把字段名放在 Format 中，让模块把 Format 交给 Envelope。**提供 Format 解决的是字段名从哪里来，注解指定哪些接口使用它。**

### 第一步，删除入口的函数注册

删除 main.go 中的 UseGlobalInterceptors 调用，也不要保留 UseInterceptorsFor。保留创建应用、设置前缀和 Listen。此时三个接口都返回原始字符串。

### 第二步，替换 interceptor.go

~~~go
package main

import (
	"context"

	"github.com/1111mp/nestix/route"
)

type Format struct {
	Field string
}

func NewFormat() *Format {
	return &Format{Field: "data"}
}

type Envelope struct {
	Format *Format `inject:""`
}

func (e *Envelope) Intercept(ctx context.Context, next route.Next) (any, error) {
	value, err := next()
	if err != nil {
		return nil, err
	}
	return map[string]any{e.Format.Field: value}, nil
}
~~~

原来的 wrap 把字段名写死了。现在 Intercept 从 e.Format.Field 读取它。请求到来时，next() 拿到下游结果，只有成功时才会使用这个字段名。

### 第三步，替换 app.module.go

~~~go
package main

import "github.com/1111mp/nestix"

var AppModule = nestix.Module{
	Providers:   []any{NewFormat},
	Controllers: []any{Controller{}, HealthController{}},
}
~~~

NewFormat 是构造函数，交给模块时不加括号。此时还没有接口使用 Envelope，Hello 仍返回字符串。

### 第四步，只给 Hello 加注解

替换 controller.go 中原有的 Hello 方法，保留其他声明。

~~~go
// @GET /:name
// @UseInterceptors Envelope
func (c *Controller) Hello(_ context.Context, in Input) (string, error) {
	return "Hello, " + in.Name + "!", nil
}
~~~

模块能自动创建同包的 Envelope。跨包时可用[类型别名或限定名](guards.md#跨包组件)指定组件。启动时它调用 NewFormat，把返回的 *Format 填入带 inject 标签的字段。无需在 main 中手动创建 Envelope。删除 NewFormat 注册且没有其他可见的 *Format 时，生成会失败。

把 NewFormat 中的 "data" 改成 "result"，保存后再试。

~~~sh
curl -i http://127.0.0.1:8080/api/hello/Ada
# 200 {"result":"Hello, Ada!"}
curl -i http://127.0.0.1:8080/api/hello/status/ping
# 200 "pong"
~~~

这说明字段名来自模块，生效范围来自方法注解。接下来把字段名改回 "data"。

### 扩大到整个控制器

删除 Hello 上的拦截器注解，保留 GET。替换 Controller 声明。

~~~go
// @Controller /hello
// @UseInterceptors Envelope
type Controller struct{}
~~~

现在 Ping 也有 data，Live 仍是字符串。若忘了删除方法注解，Hello 会得到两层 data。

### 让整个应用使用模块配置

删除控制器上的拦截器注解，将 app.module.go 中的 Providers 替换为

~~~go
Providers: []any{NewFormat, nestix.GlobalInterceptor(Envelope{})},
~~~

再请求 Live，应得到 `{"data":"ok"}`。这里写 Envelope{} 告诉模块要创建哪种拦截器，依赖仍由模块填入。普通的 Providers 声明不会让所有请求自动经过它。

### 已经有构造函数时怎么写

在 interceptor.go 末尾追加

~~~go
func NewEnvelope(format *Format) *Envelope {
	return &Envelope{Format: format}
}
~~~

如果只包装 Hello，恢复第四步的方法注解，并使用普通注册。

~~~go
Providers: []any{NewFormat, NewEnvelope},
~~~

如果全部接口都要包装，删除注解并改用全局注册。

~~~go
Providers: []any{NewFormat, nestix.GlobalInterceptor(NewEnvelope)},
~~~

两种写法都由模块把 NewFormat 的结果传给 NewEnvelope。跨模块时由提供方导出依赖，使用方导入该模块。多个请求会共享实例，单次请求的数据应放在局部变量里。

### 混用顺序

Guard 放行后按以下顺序进入，每次声明都会执行一次。

1. 模块全局拦截器。根模块优先，随后按导入广度和模块内声明顺序执行。
2. 应用全局函数。UseGlobalInterceptors 和 UseInterceptors 共用注册顺序。
3. 控制器的 @UseInterceptors。
4. 方法的 @UseInterceptors。两层注解均支持逗号列表和多行声明，按书写顺序执行。
5. UseInterceptorsFor 注册的精确路由函数。

最内层的 next 执行绑定、校验和控制器。结果或错误按相反顺序返回。任一层直接返回就会跳过剩余内层。仍未处理的错误交给[异常过滤器](filters.md)。

---

[指南目录](README.md) · 上一篇 [守卫](guards.md) · 下一篇 [依赖注入](dependency-injection.md)
