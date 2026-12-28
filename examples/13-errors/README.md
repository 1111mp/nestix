# 13 · 把业务错误转换为 404

业务代码知道访客不存在，HTTP 客户端需要稳定的错误码。用一个映射函数把两者关联起来。

[逐步教程](../../docs/guides/errors.md) · [控制器](controller.go) · [模块](app.module.go) · [入口](main.go)

先读 [errors.go](errors.go)。控制器和映射器共用同一个 `missing`。即使用 `fmt.Errorf("lookup: %w", missing)` 添加上下文，`errors.Is` 仍能认出它。映射器返回 nil 表示交回框架处理，并不会把未知错误变成成功。

模块注册控制器，入口用 SetErrorMapper 安装应用共用的映射器。只要其他方法返回同一个业务错误，客户端也会拿到相同的 404。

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

## 接入已有项目

复制 `errors.go` 到入口所在包，在 Listen 前调用 `app.SetErrorMapper(mapError)`。如果业务包已经提供 `ErrNotFound`，在映射器中直接用那个变量替换 `missing`，不要再用相同文字创建第二个错误。已有映射器时把判断加入原函数，保留其他业务分支。
