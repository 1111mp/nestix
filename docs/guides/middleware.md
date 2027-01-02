# HTTP 中间件

## 给响应加标记，只允许预览请求访问问候接口

假设新接口还在内测。你想知道请求是否到达服务，也想让没有预览标记的请求在进入业务前停下来。中间件可以直接操作 HTTP 请求和响应。这里写两个独立的函数，一个给所有接口加响应头，一个只检查问候接口。

[完整项目](../../examples/09-middleware/README.md) · [接入已有项目](#接入已有项目)

## 创建练习项目

准备 Go 1.26.4 或更高版本，确保 Go 安装的命令在 PATH 中。以下命令在存放项目的目录执行。每章使用独立目录，已安装相同版本的 CLI 可跳过第一行。

~~~sh
go install github.com/1111mp/nestix/cmd/nestix@v0.3.0
nestix new lesson09
cd lesson09
~~~

下面的路径相对于这个新目录。已有文件用整段代码替换，新文件按标题创建。保留脚手架生成的 go.mod、go.sum 和 nestix.yaml。

## 先写一个响应头，再决定是否放行

### 新建 `middleware.go`

Gin 用 `func(*gin.Context)` 表示中间件。把 `c.Next()` 当作分界线。之前的代码可以设置响应头，之后的代码可以查看下游返回的状态。等到正文已经写出再设置响应头，客户端就看不到了。

第二个函数读取的是请求头。缺少 `X-Preview: yes` 时，`AbortWithStatusJSON` 写出 403 并停止后续处理，`return` 结束当前函数。两者各有作用。预览标记可以由客户端自行填写，只适合演示流程。

~~~go
package main

import (
	"github.com/gin-gonic/gin"
)

func mark(c *gin.Context) {
	c.Header("X-Example", "hello")
	c.Next()
}
func checkPreview(c *gin.Context) {
	if c.GetHeader("X-Preview") != "yes" {
		c.AbortWithStatusJSON(403, gin.H{"code": "PREVIEW_ONLY"})
		return
	}
	c.Next()
}
~~~

## 定义接收请求的方法

### 新建 `controller.go`

这里故意不让控制器读取预览请求头。它只读取路径中的姓名。稍后移除预览限制时，这个文件完全不用改。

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

在入口先注册全局 mark，再为指定 GET 方法注册 checkPreview。为了分别观察效果，可以先注释掉 UseFor 那一行。此时两次请求都返回 200 且都有 X-Example。恢复这一行后，第一条请求变为 403，响应头仍在。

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
	app.Use(mark)
	app.UseFor("GET", "/hello/:name", checkPreview)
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
# 403 {"code":"PREVIEW_ONLY"}
curl -i -H 'X-Preview: yes' http://127.0.0.1:8080/api/hello/Ada
# 200 "Hello, Ada!"
~~~

## 动手改一次

把第二条请求的 yes 换成 no。状态应变为 403，两次都能看到 X-Example: hello。若只想观察所有请求，删除 UseFor 那一行即可。预览开关不能代替身份认证。

运行中的 `nestix dev` 会在保存源码后自动热更新。未运行 dev 时，可在项目根目录单独执行 `nestix generate` 检查生成结果，它不会启动 HTTP 服务。

## 接入已有项目

如果已经完成[控制器](controllers.md)一章，可以直接打开 lesson02 练习。把 [middleware.go](../../examples/09-middleware/middleware.go) 复制到入口所在的包。保留你自己的 `main`，在创建 app 之后、调用 Listen 之前加上下面两行。将 GET 和路径换成你的控制器声明，原有控制器和模块都不用改。

~~~go
app.Use(mark)
app.UseFor("GET", "/hello/:name", checkPreview)
~~~

例如控制器是 `/orders`、方法是 `@GET /:id`，就注册 `/orders/:id`。客户端访问的是 `/api/orders/42`。注册时既不要写全局前缀，也不要把参数替换成具体订单号。

用上方两条 curl 命令验证接入结果。只保留 `app.Use(mark)` 时，两次请求都是 200。再加上 `UseFor` 后，缺少预览头的请求变成 403，携带正确预览头的请求仍然是 200。两次都应看到 `X-Example: hello`。

如果得到 404，先确认还没改动控制器章节末尾的练习路径。如果已经改成 `/guest/:name`，请将注册路径改成 `/hello/guest/:name`，请求地址也改成 `/api/hello/guest/Ada`。

## 顺序与短路

全局中间件先进入，单路由中间件随后进入，同一层按注册顺序执行。调用 `c.Next()` 后，下游通过 [Guard](guards.md) 后进入[拦截器](interceptors.md)，在最内层的 `next()` 中绑定、校验并调用控制器。框架写出响应，中间件再逐层逆序返回。需要设置响应头时请在 `c.Next()` 前操作。

拒绝请求时调用 `c.AbortWithStatusJSON(...)` 并立即 `return`。单独返回仍可能由 Gin 继续执行下游。短路后不会绑定或调用控制器，外层中间件仍可执行退出逻辑。

## panic 与全局 Filter

中间件 panic 在响应尚未提交时转换为安全的 `route.PanicError`，依次尝试普通全局 Filter；无人接受时返回 500 和 `{"code":"INTERNAL"}`，不调用业务错误映射器。原始 panic 值不作为业务错误或客户端消息传递。

沿用现有注册方式，在入口导入 `context` 和 `github.com/1111mp/nestix/route`：

```go
app.UseGlobalFilters(route.Catch[route.PanicError](func(ctx context.Context, _ route.PanicError) *route.Error {
    return &route.Error{Status: 500, Code: "REQUEST_FAILED"}
}))
```

模块中的普通 `nestix.GlobalFilter` 同样适用；控制器和方法 Filter 不参与。依赖请求级 Provider 的全局 Filter 在此阶段被跳过，应用启动时提示一次，不会为了处理 middleware panic 提前创建 endpoint Scope。Filter 可通过 `route.ExecutionFrom(ctx)` 获取原始请求，控制器/方法元数据不可用，先检查 `HasHandler()`。

`c.Error(err)` 继续作为 Gin 错误记录，不自动转成失败响应；业务校验优先使用 Guard，或在 middleware 中显式 Abort 并返回。未知 URL 以 `route.NotFoundError` 进入普通全局 Filter，默认返回 JSON 404 NOT_FOUND；已写出的响应保持原样。

恢复边界仅在应用同时有用户 middleware 和普通全局 Filter 时启用。启用后，endpoint 的 Filter/mapper 失败会先安全兜底，再返回到外层 `c.Next()` 后置逻辑，避免异常被重复分派。middleware 自身 panic 仍按 Go 调用栈展开，不保证其后置语句继续执行；必须执行的清理使用 defer。后置逻辑不要在下游已写出响应后追加正文。

## 请求上下文

从 `c.Request.Context()` 派生上下文，再通过 `c.Request = c.Request.WithContext(ctx)` 传给后续处理，保留客户端取消信号和截止时间。中间件可能并发运行，请将请求数据保存在请求内。

## 与 [NestJS Middleware](https://docs.nestjs.com/middleware) 对照

Nestix 复用 Gin 的处理函数。用不带 X-Preview 的请求验证短路。如果仍执行了业务方法，检查是否只写了 return，遗漏了 Abort。

返回[请求生命周期](request-lifecycle.md) · [应用开发指南](README.md)

---

[指南目录](README.md) · 上一篇 [模块](modules.md) · 下一篇 [异常处理](errors.md)
