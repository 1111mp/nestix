# HTTP 错误处理

在 [REST 示例](../../examples/07-rest-api/README.md)目录直接运行 `nestix dev`。查询不存在的任务时，控制器返回 `&route.Error{Status: 404, Code: "TASK_NOT_FOUND"}`，客户端收到 HTTP 404 和 `{"code":"TASK_NOT_FOUND"}`。用 `fmt.Errorf("lookup: %w", err)` 包装错误仍保留这个结果。

## 按应用映射错误

如果业务层只返回领域错误，可以在 `main.go` 中集中转换。在 REST 示例副本里，给 `main.go` 增加 `errors` 和 `github.com/1111mp/nestix/route` 两个导入，在包级声明：

~~~go
var errTaskMissing = errors.New("task lookup failed")
~~~

将 `controller.go` 的 `missing()` 改为返回 `errTaskMissing`，移除该文件不再使用的 `route` 导入。在 `app.Listen` 前注册映射器：

~~~go
app.SetErrorMapper(func(err error) *route.Error {
    if errors.Is(err, errTaskMissing) {
        return &route.Error{Status: 404, Code: "TASK_NOT_FOUND"}
    }
    return nil
})
~~~

保存并等开发服务重启。在空任务列表下执行 `curl -i http://127.0.0.1:8080/api/tasks/1`，响应应与修改前相同。映射器只影响当前 App，可能被多个请求并发调用。启动前重复设置以最后一次为准，传入 `nil` 可取消。仅使用可公开的固定错误码，避免把 `err.Error()`、请求内容或内部堆栈作为 `Code`。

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

[指南目录](README.md) · [上一篇 · 混合参数绑定](binding.md) · [下一篇 · 请求生命周期](request-lifecycle.md)
