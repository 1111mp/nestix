# HTTP 错误处理

## 把业务错误转换为 404

业务代码知道访客不存在，HTTP 客户端需要稳定的错误码。用一个映射函数把两者关联起来。

[示例 13](../../examples/13-errors/README.md) · [完整 main.go](../../examples/13-errors/main.go) · [所有指南](README.md)

## 第一步，编写处理逻辑

声明 missing 并在找不到访客时返回它。mapError 使用 errors.Is 识别这个错误，返回对外公开的状态码和错误码。其他错误返回 nil，交给默认处理。

下面两段依次组成同一个 `main.go`。示例已经包含完整代码，可以直接运行。

~~~go
package main

import (
	"context"
	"errors"
	"github.com/1111mp/nestix"
	"github.com/1111mp/nestix/route"
	"log"
)

var missing = errors.New("guest missing")

func mapError(err error) *route.Error {
	if errors.Is(err, missing) {
		return &route.Error{Status: 404, Code: "GUEST_NOT_FOUND"}
	}
	return nil
}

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

## 第二步，接入应用

在 Listen 前调用 app.SetErrorMapper(mapError)。控制器只需返回错误，无需写响应。

~~~go
var AppModule = nestix.Module{
	Controllers: []any{Controller{}},
}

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

在 Nestix 仓库根目录执行（macOS / Linux，Go 1.26.4+、Python 3.10+、curl）。首次运行需要下载依赖。一次只启动一个示例，看到 Ready 后保留终端。

~~~sh
python3 examples/run.py 13-errors
~~~

另开终端执行。注释列出预期状态码和正文。

~~~sh
curl -i http://127.0.0.1:8080/api/hello/unknown
# 404 {"code":"GUEST_NOT_FOUND"}
curl -i http://127.0.0.1:8080/api/hello/Ada
# 200 "Hello, Ada!"
~~~

## 动手改一次

移除映射后再请求 unknown，普通错误默认返回 500 INTERNAL。若包装后丢失 404，检查 fmt.Errorf 是否使用 %w。

运行时修改终端显示的临时副本，保存后 dev 会自动热更新。退出后副本会删除。要保留练习，修改仓库里的示例再重新运行。未运行 dev 时，可在[已激活的持久副本](../../examples/README.md#本地预览--local-preview)中单独执行 `nestix generate` 检查生成结果。

## 响应规则

映射器收到 Guard 拒绝请求时返回的错误，或拦截器链最终返回的错误（包括透传的绑定、校验和控制器错误）。若未配置或返回 `nil`，框架按 `errors.As` 语义查找首个 `*route.Error`。响应只包含 `code`，内容类型为 `application/json; charset=utf-8`。

| 默认场景 | HTTP 状态 | code |
| --- | --- | --- |
| JSON、查询参数、路径参数或校验失败 | 400 | INVALID_ARGUMENT |
| POST / PUT 请求体超过 1 MiB | 413 | BODY_TOO_LARGE |
| POST / PUT 未使用 application/json | 415 | UNSUPPORTED_MEDIA_TYPE |
| 业务错误 | 400–599 | 非空的公开错误码 |
| 未识别的错误、状态越界或错误码为空 | 500 | INTERNAL |

序列化失败和请求链 panic（包括映射器 panic）直接返回 500 INTERNAL，不调用或重试映射器。已经写出的响应保持原样。未匹配路由沿用 Gin 的 404 纯文本响应，不经过映射器。

## 与 [NestJS Exception Filters](https://docs.nestjs.com/exception-filters) 对照

Nestix 在 App 上设置一个映射函数。若预期 404 却得到 500，检查包装错误时是否使用了 %w，以及映射结果是否包含有效状态和非空错误码。不要在映射函数中直接写响应。

返回[请求生命周期](request-lifecycle.md) · [应用开发指南](README.md)

---

[指南目录](README.md) · 上一篇 [中间件](middleware.md) · 下一篇 [参数绑定与校验](binding.md)
