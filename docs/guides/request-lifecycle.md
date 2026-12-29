# 请求生命周期

## 从日志看出请求停在哪里

同一个接口返回 401、400 和 200，应该先查哪一层？这次给每一步留下日志。保持路径不变，先补上凭据，再修正姓名长度。观察哪条日志第一次出现，就能定位上一次请求停在哪里。

[完整项目](../../examples/16-request-lifecycle/README.md) · [接入已有项目](#接入已有项目)

## 创建练习项目

使用支持 Guard 自动构造的配套 CLI 和框架，在空目录执行以下命令。

~~~sh
nestix new lesson16
cd lesson16
~~~

跟随源码练习时，可改在仓库根目录执行下面这组命令，使用与当前源码一致的 CLI 和框架。需要 Go 1.26.4+、Python 3.10+ 和 macOS 或 Linux。跳过脚本打印的 users 练习。

~~~sh
TRY_DIR="$HOME/nestix-lesson16" sh scripts/try.sh
cd "$HOME/nestix-lesson16/shop"
. ../activate
~~~

下面的路径相对于这个新目录。已有文件用整段代码替换，新文件按标题创建。保留脚手架生成的 go.mod、go.sum 和 nestix.yaml。

## 在入口、认证和业务调用前后记录日志

### 新建 `trace.go`

两个 Next 的范围不同。Gin 的 `c.Next()` 包含 Guard 和响应写入。拦截器的 `next()` 在认证通过后才有机会执行，能看到输入错误和业务错误。下面的固定令牌仅用于本地练习。

~~~go
package main

import (
	"context"
	"log"
	"net/http"

	"github.com/1111mp/nestix/route"
	"github.com/gin-gonic/gin"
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
~~~

## 定义接收请求的方法

### 新建 `controller.go`

给姓名增加最短长度，再在方法第一行打印 controller。只要通过认证但姓名过短，就能观察到拦截器退出而控制器从未进入。

~~~go
package main

import (
	"context"
	"log"
)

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

## 把功能接到应用里

方法注解自动创建同包的 TokenGuard，入口把 trace 和 observe 注册到所有接口。注册行的前后位置不能把拦截器移到 Guard 之前。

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
	app.Use(trace)
	app.UseInterceptors(observe)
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
# 401 {"code":"UNAUTHORIZED"}
curl -i -H 'Authorization: Bearer demo' http://127.0.0.1:8080/api/hello/A
# 400 {"code":"INVALID_ARGUMENT"}
curl -i -H 'Authorization: Bearer demo' http://127.0.0.1:8080/api/hello/Ada
# 200 "Hello, Ada!"
~~~

## 动手改一次

对照运行终端。401 只有 middleware in → guard → middleware out。400 有 interceptor in 和 interceptor out, error=true，没有 controller。200 在两条拦截器日志之间多出 controller，退出时 error=false。

运行中的 `nestix dev` 会在保存源码后自动热更新。未运行 dev 时，可在项目根目录单独执行 `nestix generate` 检查生成结果，它不会启动 HTTP 服务。

## 接入已有项目

排查自己的项目时，只复制 `trace` 和 `observe` 及其依赖，在 Listen 前用 `app.Use(trace)` 和 `app.UseInterceptors(observe)` 注册。保留现有认证逻辑。只记录阶段和是否出错，避免记录凭据或请求正文。

## 正常请求

应用启动时完成[配置读取和依赖构造](app-config.md)。下面以匹配到控制器的一次请求为例。

| 顺序 | 阶段 | 可以观察到什么 |
| --- | --- | --- |
| 1 | [中间件](middleware.md) | 全局先进入，指定路由随后进入。此时可以写请求 ID 响应头。 |
| 2 | [Guard](guards.md) | 全局、控制器、方法逐层追加。后续步骤收到检查通过后的上下文。 |
| 3 | [拦截器](interceptors.md)进入 | 全局在外，路由在内。调用 next 继续。 |
| 4 | [参数绑定](binding.md) | 按方法读取 JSON，再绑定查询和路径字段，执行 [Pipes](pipes.md) 后统一校验。 |
| 5 | 控制器 | 调用业务服务，返回结果和错误。 |
| 6 | 拦截器退出 | 路由先处理返回值，再交给全局。 |
| 7 | [HTTP 响应](http-response.md) | 写出成功结果或执行[错误映射](errors.md)，随后逐层返回中间件。 |

## 上下文怎样传到 Filter

中间件在路由执行上下文创建前进入。要传递请求 ID，可在 `c.Next()` 前用 `c.Request = c.Request.WithContext(ctx)` 写回从请求派生的上下文。此时不要依赖控制器或方法信息。中间件自身的 panic 不进入路由的 Filter。

进入 Guard 后，使用 [route.ExecutionFrom(ctx)](execution-context.md) 读取当前目标、Reflector 和请求快照。Guard 放行时返回原 `ctx` 或从它派生的子上下文。比如认证 Guard 验证身份后返回 `context.WithValue(ctx, userKey{}, user), nil`，授权 Guard 就能读取该用户。请勿用 `context.Background()` 替换请求上下文，否则会丢失目标、身份和取消信号。

### 错误什么时候进入 Filter？

以先认证、后授权的接口为例，注册[异常过滤器](filters.md)后，可以按出错阶段判断它能读取哪些信息。

| 请求停在哪里 | Filter 收到的上下文 |
| --- | --- |
| 第一个 Guard 拒绝或 panic | 路由初始上下文，保留中间件传入的请求 ID，没有认证身份。 |
| 认证通过，授权 Guard 拒绝或 panic | 认证 Guard 放行时返回的上下文。即使授权 Guard 同时返回子上下文和错误，也不会传入该子上下文。 |
| 所有 Guard 通过，拦截器、Pipe 或控制器抛出未恢复的 panic | 最后一个 Guard 放行时返回的上下文，错误为 `route.PanicError{}`。 |
| 绑定、Pipe、标签校验、控制器或拦截器返回错误 | 同样使用最后一次放行的上下文。Filter 收到的是最外层拦截器最终返回的错误。 |

Guard 拒绝时不进入拦截器。拦截器从内向外返回，若其中一层短路或把错误转成成功结果，且外层也返回成功，Filter 不会执行。`next()` 不接收上下文参数，拦截器内自行派生的子上下文只影响显式使用它的调用。

### 取消和超时

请求取消或超过截止时间时，派生上下文仍能通过 `ctx.Done()` 和 `ctx.Err()` 感知。框架不会自动跳过后续组件或指定超时响应。将 `ctx` 传给数据库和下游调用，及时返回错误，再按业务需要映射响应。客户端断开后可能收不到响应。

## 排查重复响应

中间件自行响应时要 Abort 并返回。拦截器短路时直接返回值或错误，由框架写响应。控制器返回错误时，外层拦截器可检查并透传错误。未配置异常过滤器时，未恢复的 panic 由框架处理，响应尚未写出时返回 500 INTERNAL，已经写出时不会再追加一份 JSON。

两种生成布局共用以上顺序。运行中的 `nestix dev` 会在保存代码后热更新。未运行 dev 时可单独执行 `nestix generate` 检查装配，实际响应仍需启动服务验证。

---

[指南目录](README.md) · 上一篇 [Provider 初始化错误](provider-errors.md) · 下一篇 [应用配置](app-config.md)
