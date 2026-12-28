# 13 · 把业务错误转换为 404

业务代码知道访客不存在，HTTP 客户端需要稳定的错误码。用一个映射函数把两者关联起来。

[逐步教程](../../docs/guides/errors.md) · [完整代码](main.go)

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

运行时修改终端显示的临时副本，保存后 dev 会自动热更新。退出后副本会删除。要保留练习，修改仓库里的示例再重新运行。未运行 dev 时，可在[已激活的持久副本](../README.md#本地预览--local-preview)中单独执行 `nestix generate` 检查生成结果。

## 读懂 main.go

1. 声明 missing 并在找不到访客时返回它。mapError 使用 errors.Is 识别这个错误，返回对外公开的状态码和错误码。其他错误返回 nil，交给默认处理。
2. 在 Listen 前调用 app.SetErrorMapper(mapError)。控制器只需返回错误，无需写响应。
