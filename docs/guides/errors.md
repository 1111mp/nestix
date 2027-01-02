# HTTP 错误处理

## 把访客不存在转换成有意义的 404

同样是找不到，访问不存在的 URL 和查询不到访客是两件事。这里让 `/hello/unknown` 正常匹配控制器，再由业务返回一个可识别的错误。通过错误映射器，客户端能获得稳定的错误码，服务内部的错误文本不会直接暴露。

[完整项目](../../examples/13-errors/README.md) · [接入已有项目](#接入已有项目)

## 错误映射作用在哪里？

`app.SetErrorMapper` 为整个应用设置错误映射函数。返回 nil 时继续默认映射。如果方法、控制器或全局注册了[异常过滤器](filters.md)，只有未命中的普通错误会进入映射器。需要区分业务场景时，可以像下文一样定义可识别的业务错误，再集中映射。

## 创建练习项目

准备 Go 1.26.4 或更高版本，确保 Go 安装的命令在 PATH 中。以下命令在存放项目的目录执行。每章使用独立目录，已安装相同版本的 CLI 可跳过第一行。

~~~sh
go install github.com/1111mp/nestix/cmd/nestix@v0.3.0
nestix new lesson13
cd lesson13
~~~

下面的路径相对于这个新目录。已有文件用整段代码替换，新文件按标题创建。保留脚手架生成的 go.mod、go.sum 和 nestix.yaml。

## 定义业务错误和公开错误码

### 新建 `errors.go`

控制器和映射器共用同一个 `missing`。即使用 `fmt.Errorf("lookup: %w", missing)` 添加上下文，`errors.Is` 仍能认出它。映射器返回 nil 表示交回框架处理，并不会把未知错误变成成功。

~~~go
package main

import (
	"errors"

	"github.com/1111mp/nestix/route"
)

var missing = errors.New("guest missing")

func mapError(err error) *route.Error {
	if errors.Is(err, missing) {
		return &route.Error{Status: 404, Code: "GUEST_NOT_FOUND"}
	}
	return nil
}
~~~

## 定义接收请求的方法

### 新建 `controller.go`

用 unknown 模拟查不到访客。方法返回错误时，第一个返回值不会作为成功正文发出。正常姓名仍然返回 200。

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
	if in.Name == "unknown" {
		return "", missing
	}
	return "Hello, " + in.Name + "!", nil
}
~~~

## 把功能接到应用里

模块注册控制器，入口用 SetErrorMapper 安装应用共用的映射器。只要其他方法返回同一个业务错误，客户端也会拿到相同的 404。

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
	app.SetErrorMapper(mapError)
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
curl -i http://127.0.0.1:8080/api/hello/unknown
# 404 {"code":"GUEST_NOT_FOUND"}
curl -i http://127.0.0.1:8080/api/hello/Ada
# 200 "Hello, Ada!"
~~~

## 动手改一次

移除映射后再请求 unknown，普通错误默认返回 500 INTERNAL。若包装后丢失 404，检查 fmt.Errorf 是否使用 %w。

运行中的 `nestix dev` 会在保存源码后自动热更新。未运行 dev 时，可在项目根目录单独执行 `nestix generate` 检查生成结果，它不会启动 HTTP 服务。

## 接入已有项目

复制 `errors.go` 到入口所在包，在 Listen 前调用 `app.SetErrorMapper(mapError)`。如果业务包已经提供 `ErrNotFound`，在映射器中直接用那个变量替换 `missing`，不要再用相同文字创建第二个错误。已有映射器时把判断加入原函数，保留其他业务分支。

## 响应规则

映射器收到 Guard 拒绝请求时返回的错误，或拦截器链最终返回的错误（包括透传的绑定、校验和控制器错误）。若未配置或返回 `nil`，框架按 `errors.As` 语义查找首个 `*route.Error`。响应只包含 `code`，内容类型为 `application/json; charset=utf-8`。

| 默认场景 | HTTP 状态 | code |
| --- | --- | --- |
| JSON、表单、查询参数、路径参数或标签校验失败 | 400 | INVALID_ARGUMENT |
| 声明 JSON 或表单输入的请求体超过配置上限（默认 1 MiB） | 413 | BODY_TOO_LARGE |
| 正文 Content-Type 与输入声明的 JSON 或表单格式不匹配 | 415 | UNSUPPORTED_MEDIA_TYPE |
| 业务错误 | 400–599 | 非空的公开错误码 |
| 未识别的错误、状态越界或错误码为空 | 500 | INTERNAL |

成功响应编码失败先以 `route.ResponseEncodingError` 进入 endpoint Filter；无人接受时返回 500 INTERNAL，不调用业务映射器。映射器自身 panic 也返回 500 INTERNAL，不重试映射器。端点 panic 可由过滤器按 `route.PanicError` 处理；middleware panic 只尝试普通全局 Filter，不创建 endpoint Scope。无人接受时直接返回 500 INTERNAL，不调用业务 mapper。已经写出的响应保持原样。未匹配路由以 `route.NotFoundError` 进入普通全局 Filter，无人接受时返回 `404 {"code":"NOT_FOUND"}`，不经过业务映射器。

## 与 [NestJS Exception Filters](https://docs.nestjs.com/exception-filters) 对照

`@UseFilters` 从方法到控制器再到全局查找，首次命中就结束。SetErrorMapper 为整个 App 提供后备映射。若预期 404 却得到 500，检查包装错误时是否使用了 %w，以及映射结果是否包含有效状态和非空错误码。不要在映射函数中直接写响应。

返回[请求生命周期](request-lifecycle.md) · [应用开发指南](README.md)

---

[指南目录](README.md) · 上一篇 [中间件](middleware.md) · 下一篇 [参数绑定与校验](binding.md)

DTO 的 Validate() error 返回值沿现有拦截器、异常过滤器和错误映射链处理。返回 route.Error 可指定客户端状态和错误码，普通错误默认返回 500 INTERNAL，不会自动转为 400。详见[自定义输入校验](binding.md#自定义输入校验)。
