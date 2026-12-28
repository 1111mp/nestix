# 09 · 只让预览请求通过

中间件可以在进入业务前读取请求头、写响应头，或直接结束请求。这里为所有响应加一个标记，只对问候接口检查预览开关。

[逐步教程](../../docs/guides/middleware.md) · [完整代码](main.go)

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

运行时修改终端显示的临时副本，保存后 dev 会自动热更新。退出后副本会删除。要保留练习，修改仓库里的示例再重新运行。未运行 dev 时，可在[已激活的持久副本](../README.md#本地预览--local-preview)中单独执行 `nestix generate` 检查生成结果。

## 读懂 main.go

1. 先写 mark，在 c.Next() 前设置响应头，避免下游已经提交响应。再写 checkPreview，缺少开关时用 AbortWithStatusJSON 停止后续处理，并用 return 结束当前函数。
2. 在创建应用后、Listen 前用 app.Use(mark) 全局注册，再用 UseFor 指定方法和路径。注册写 /hello/:name，请求才带 /api 和真实姓名。
