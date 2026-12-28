# 09 · 只让预览请求通过

中间件可以在进入业务前读取请求头、写响应头，或直接结束请求。这里为所有响应加一个标记，只对问候接口检查预览开关。

[逐步教程](../../docs/guides/middleware.md) · [控制器](controller.go) · [模块](app.module.go) · [入口](main.go)

先读 [middleware.go](middleware.go)。Gin 用 `func(*gin.Context)` 表示中间件。把 `c.Next()` 当作分界线。之前的代码可以设置响应头，之后的代码可以查看下游返回的状态。等到正文已经写出再设置响应头，客户端就看不到了。

第二个函数读取的是请求头。缺少 `X-Preview: yes` 时，`AbortWithStatusJSON` 写出 403 并停止后续处理，`return` 结束当前函数。两者各有作用。预览标记可以由客户端自行填写，只适合演示流程。

在入口先注册全局 mark，再为指定 GET 方法注册 checkPreview。为了分别观察效果，可以先注释掉 UseFor 那一行。此时两次请求都返回 200 且都有 X-Example。恢复这一行后，第一条请求变为 403，响应头仍在。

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

## 接入已有项目

把 `middleware.go` 复制到入口所在的包。保留你自己的 `main`，在创建 app 之后、调用 Listen 之前加上下面两行。将 GET 和路径换成你的控制器声明，原有控制器和模块都不用改。

~~~go
app.Use(mark)
app.UseFor("GET", "/hello/:name", checkPreview)
~~~

例如控制器是 `/orders`、方法是 `@GET /:id`，就注册 `/orders/:id`。客户端访问的是 `/api/orders/42`。注册时既不要写全局前缀，也不要把参数替换成具体订单号。
