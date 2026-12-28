# 请求生命周期

## 定位请求在哪一步停止

同一个接口有时返回 401，有时返回 400。让中间件、Guard、拦截器和控制器分别打印日志，用三个请求定位原因。

[示例 16](../../examples/16-request-lifecycle/README.md) · [完整 main.go](../../examples/16-request-lifecycle/main.go) · [所有指南](README.md)

## 第一步，编写处理逻辑

trace 用 c.Next() 包住整次处理。Guard 先检查演示令牌，observe 用 next() 包住校验和业务方法。控制器只在姓名长度达到两个字符时打印 controller。

下面两段依次组成同一个 `main.go`。示例已经包含完整代码，可以直接运行。

~~~go
package main

import (
	"context"
	"github.com/1111mp/nestix"
	"github.com/1111mp/nestix/route"
	"github.com/gin-gonic/gin"
	"log"
	"net/http"
)

type TokenGuard struct{}

func (*TokenGuard) CanActivate(ctx context.Context, h http.Header) (context.Context, error) {
	log.Print("guard")
	if len(h.Values("Authorization")) != 1 || h.Get("Authorization") != "Bearer demo" {
		return nil, &route.Error{Status: 401, Code: "UNAUTHORIZED"}
	}
	return ctx, nil
}
func trace(c *gin.Context) {
	log.Print("middleware in")
	c.Next()
	log.Print("middleware out")
}
func observe(ctx context.Context, next route.Next) (any, error) {
	log.Print("interceptor in")
	value, err := next()
	log.Print("interceptor out, error=", err != nil)
	return value, err
}

// @Controller /hello
type Controller struct{}
type Input struct {
	Name string `uri:"name" binding:"required,min=2"`
}

// @GET /:name
// @UseGuards TokenGuard
func (c *Controller) Hello(_ context.Context, in Input) (string, error) {
	log.Print("controller")
	return "Hello, " + in.Name + "!", nil
}
~~~

## 第二步，接入应用

注册 trace 和 observe，把 TokenGuard 放进 Providers 并在方法上引用它。这里故意不打印令牌和请求体。

~~~go
var AppModule = nestix.Module{
	Providers:   []any{TokenGuard{}},
	Controllers: []any{Controller{}},
}

func main() {
	app := nestix.New(AppModule)
	app.SetGlobalPrefix("/api")
	app.Use(trace)
	app.UseInterceptors(observe)
	if err := app.Listen(":8080"); err != nil {
		log.Fatal(err)
	}
}
~~~

## 运行并验证

在 Nestix 仓库根目录执行（macOS / Linux，Go 1.26.4+、Python 3.10+、curl）。首次运行需要下载依赖。一次只启动一个示例，看到 Ready 后保留终端。

~~~sh
python3 examples/run.py 16-request-lifecycle
~~~

另开终端执行。注释列出预期状态码和正文。

~~~sh
curl -i http://127.0.0.1:8080/api/hello/Ada
# 401 {"code":"UNAUTHORIZED"}
curl -i -H 'Authorization: Bearer demo' http://127.0.0.1:8080/api/hello/A
# 400 {"code":"INVALID_ARGUMENT"}
curl -i -H 'Authorization: Bearer demo' http://127.0.0.1:8080/api/hello/Ada
# 200 "Hello, Ada!"
~~~

## 动手改一次

对照运行终端。401 只有 middleware in → guard → middleware out。400 有 interceptor in 和 interceptor out, error=true，没有 controller。200 在两条拦截器日志之间多出 controller，退出时 error=false。

运行时修改终端显示的临时副本，保存后 dev 会自动热更新。退出后副本会删除。要保留练习，修改仓库里的示例再重新运行。未运行 dev 时，可在[已激活的持久副本](../../examples/README.md#本地预览--local-preview)中单独执行 `nestix generate` 检查生成结果。

## 正常请求

应用启动时完成[配置读取和依赖构造](app-config.md)。下面以匹配到控制器的一次请求为例。

| 顺序 | 阶段 | 可以观察到什么 |
| --- | --- | --- |
| 1 | [中间件](middleware.md) | 全局先进入，指定路由随后进入。此时可以写请求 ID 响应头。 |
| 2 | [Guard](guards.md) | 全局、控制器、方法逐层追加。后续步骤收到检查通过后的上下文。 |
| 3 | [拦截器](interceptors.md)进入 | 全局在外，路由在内。调用 next 继续。 |
| 4 | [参数绑定](binding.md) | 按方法读取 JSON，再绑定查询和路径字段，最后统一校验。 |
| 5 | 控制器 | 调用业务服务，返回结果和错误。 |
| 6 | 拦截器退出 | 路由先处理返回值，再交给全局。 |
| 7 | HTTP 响应 | 写出成功结果或执行[错误映射](errors.md)，随后逐层返回中间件。 |

## 排查重复响应

中间件自行响应时要 Abort 并返回。拦截器短路时直接返回值或错误，由框架写响应。控制器返回错误时，外层拦截器可检查并透传错误。未恢复的 panic 由框架处理，响应尚未写出时返回 500 INTERNAL，已经写出时不会再追加一份 JSON。

两种生成布局共用以上顺序。运行中的 `nestix dev` 会在保存代码后热更新。未运行 dev 时可单独执行 `nestix generate` 检查装配，实际响应仍需启动服务验证。

---

[指南目录](README.md) · 上一篇 [Provider 初始化错误](provider-errors.md) · 下一篇 [应用配置](app-config.md)
