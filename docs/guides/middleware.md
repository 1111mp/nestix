# HTTP 中间件

## 只让预览请求通过

中间件可以在进入业务前读取请求头、写响应头，或直接结束请求。这里为所有响应加一个标记，只对问候接口检查预览开关。

[示例 09](../../examples/09-middleware/README.md) · [完整 main.go](../../examples/09-middleware/main.go) · [所有指南](README.md)

## 实现一个中间件

Gin 中间件是一个接收 *gin.Context 的函数。它可以读取请求、修改响应，也可以决定是否继续处理。

先写 mark，在 c.Next() 前设置响应头，避免下游已经提交响应。再写 checkPreview，缺少开关时用 AbortWithStatusJSON 停止后续处理，并用 return 结束当前函数。

下面各段依次组成同一个 `main.go`。示例已经包含完整代码，可以直接运行。

~~~go
package main

import (
	"context"
	"github.com/1111mp/nestix"
	"github.com/gin-gonic/gin"
	"log"
)

func mark(c *gin.Context) {
	c.Header("X-Example", "hello")
	c.Next()
}
~~~

## 只允许预览请求

下面的函数只负责检查请求头。通过检查时调用 `c.Next()`，拒绝时返回固定的 JSON。

~~~go
func checkPreview(c *gin.Context) {
	if c.GetHeader("X-Preview") != "yes" {
		c.AbortWithStatusJSON(403, gin.H{"code": "PREVIEW_ONLY"})
		return
	}
	c.Next()
}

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

## 注册全局中间件和路由中间件

在创建应用后、Listen 前用 app.Use(mark) 全局注册，再用 UseFor 指定方法和路径。注册写 /hello/:name，请求才带 /api 和真实姓名。

~~~go
var AppModule = nestix.Module{
	Controllers: []any{Controller{}},
}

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

在 Nestix 仓库根目录执行（macOS / Linux，Go 1.26.4+、Python 3.10+、curl）。首次运行需要下载依赖。一次只启动一个示例，看到 Ready 后保留终端。

~~~sh
python3 examples/run.py 09-middleware
~~~

另开终端执行。注释列出预期状态码和正文。

~~~sh
curl -i http://127.0.0.1:8080/api/hello/Ada
# 403 {"code":"PREVIEW_ONLY"}
curl -i -H 'X-Preview: yes' http://127.0.0.1:8080/api/hello/Ada
# 200 "Hello, Ada!"
~~~

## 动手改一次

把第二条请求的 yes 换成 no。状态应变为 403，两次都能看到 X-Example: hello。若只想观察所有请求，删除 UseFor 那一行即可。预览开关不能代替身份认证。

运行时修改终端显示的临时副本，保存后 dev 会自动热更新。退出后副本会删除。要保留练习，修改仓库里的示例再重新运行。未运行 dev 时，可在[已激活的持久副本](../../examples/README.md#本地预览--local-preview)中单独执行 `nestix generate` 检查生成结果。

## 顺序与短路

全局中间件先进入，单路由中间件随后进入，同一层按注册顺序执行。调用 `c.Next()` 后，下游通过 [Guard](guards.md) 后进入[拦截器](interceptors.md)，在最内层的 `next()` 中绑定、校验并调用控制器。框架写出响应，中间件再逐层逆序返回。需要设置响应头时请在 `c.Next()` 前操作。

拒绝请求时调用 `c.AbortWithStatusJSON(...)` 并立即 `return`。单独返回仍可能由 Gin 继续执行下游。短路后不会绑定或调用控制器，外层中间件仍可执行退出逻辑。

中间件 panic 时，框架在响应尚未提交时返回 500 和 `{"code":"INTERNAL"}`。已写出的响应保持原样。中间件自身不要在下游写出响应后追加正文。

## 请求上下文

从 `c.Request.Context()` 派生上下文，再通过 `c.Request = c.Request.WithContext(ctx)` 传给后续处理，保留客户端取消信号和截止时间。中间件可能并发运行，请将请求数据保存在请求内。

## 与 [NestJS Middleware](https://docs.nestjs.com/middleware) 对照

Nestix 复用 Gin 的处理函数。用不带 X-Preview 的请求验证短路。如果仍执行了业务方法，检查是否只写了 return，遗漏了 Abort。

返回[请求生命周期](request-lifecycle.md) · [应用开发指南](README.md)

---

[指南目录](README.md) · 上一篇 [模块](modules.md) · 下一篇 [异常处理](errors.md)
