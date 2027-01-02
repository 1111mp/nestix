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

## 记录框架故障

`New` 默认捕获当时的 `slog.Default()`，记录恢复的 panic、未处理的内部错误、成功响应编码故障及框架响应写出失败。普通 404、显式 `route.Error` 和由 Filter/mapper 接管的普通业务错误不自动记为故障；panic 与编码/写出故障即使被 Filter 接管也保留诊断。Filter 仍只收到安全分类，客户端响应不包含原始原因或堆栈。

在入口、`Init` 或 `Listen` 之前配置（`logger` 为标准库 `*slog.Logger`）：

~~~go
app.SetErrorLogger(logger)
// 如需完全关闭框架 HTTP 故障日志：
app.SetErrorLogger(nil)
~~~

### 开发环境与生产环境

两种环境采用相同的异常处理与故障记录规则，不根据 Gin debug/release 模式关闭生产日志。开发时可以使用文本格式，生产时使用结构化 JSON；格式由应用自行选择，框架不额外引入环境变量约定。导入 `log/slog` 和 `os`，在入口选择其中一种：

~~~go
// 开发环境：便于终端阅读。
app.SetErrorLogger(slog.New(slog.NewTextHandler(os.Stderr, nil)))
// 生产环境：便于日志系统采集。
app.SetErrorLogger(slog.New(slog.NewJSONHandler(os.Stderr, nil)))
~~~

这与开发监督器的访问日志独立。生产故障日志不能代替访问日志或请求完成指标；`ServeHTTP` 返回也不表示客户端已消费全部响应。

日志包含捕获边界 `boundary`、方法 `method`、路由模板 `pattern`、原始原因 `cause`、`panic`、`committed` 和 `status_at_fault`。后者是故障发生时的状态，不是最终响应状态；尚未提交时可能仍为默认 200。边界描述捕获位置，不声称精确识别 Guard/Pipe/Controller 中的业务根因。未知路径不记录原始 URL 或 query。框架不自动采集请求正文、headers 或凭据，但原始 cause 和堆栈仍可能包含内部信息，日志应按内部诊断数据管理，可通过 slog Handler 或 ReplaceAttr 处理敏感内容。

只有发生 panic 且 logger 启用 Error 级别时才采集堆栈，普通 error 不采集。同一故障只在所属捕获点记录；若 Filter 随后也 panic，会另记这次独立故障。日志 Handler 自身 panic 被隔离，不重新进入 Filter 或递归调用 logger；这种情况下该条日志可能丢失。Handler 返回的错误由标准 slog 规则处理，框架不新增重试或备用输出。

日志 Handler 接收原始 HTTP request.Context；Guard/Interceptor 的派生 context 不会自动写回原始请求，也不保证其中事务或 span 在故障日志发生时仍有效。

日志同步执行，不启动 goroutine、缓冲队列或共享请求计数。多个请求可能并发调用同一 Handler，需由 Handler 保证并发安全；慢输出会延长故障请求，内部锁和输出背压由日志实现承担。`c.Error()` 保持原有 Gin 诊断语义，不自动把所有业务记录写入框架故障日志。

## 与 [NestJS Exception Filters](https://docs.nestjs.com/exception-filters) 对照

`@UseFilters` 从方法到控制器再到全局查找，首次命中就结束。SetErrorMapper 为整个 App 提供后备映射。若预期 404 却得到 500，检查包装错误时是否使用了 %w，以及映射结果是否包含有效状态和非空错误码。不要在映射函数中直接写响应。

返回[请求生命周期](request-lifecycle.md) · [应用开发指南](README.md)

---

[指南目录](README.md) · 上一篇 [中间件](middleware.md) · 下一篇 [参数绑定与校验](binding.md)

DTO 的 Validate() error 返回值沿现有拦截器、异常过滤器和错误映射链处理。返回 route.Error 可指定客户端状态和错误码，普通错误默认返回 500 INTERNAL，不会自动转为 400。详见[自定义输入校验](binding.md#自定义输入校验)。
