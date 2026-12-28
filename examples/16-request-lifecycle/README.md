# 16 · 定位请求在哪一步停止

同一个接口有时返回 401，有时返回 400。让中间件、Guard、拦截器和控制器分别打印日志，用三个请求定位原因。

[逐步教程](../../docs/guides/request-lifecycle.md) · [控制器](controller.go) · [模块](app.module.go) · [入口](main.go)

先读 [trace.go](trace.go)。两个 Next 的范围不同。Gin 的 `c.Next()` 包含 Guard 和响应写入。拦截器的 `next()` 在认证通过后才有机会执行，能看到输入错误和业务错误。下面的固定令牌仅用于本地练习。

方法注解自动创建同包的 TokenGuard，入口把 trace 和 observe 注册到所有接口。注册行的前后位置不能把拦截器移到 Guard 之前。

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

运行时修改终端显示的临时副本，保存后 dev 会自动热更新。退出后副本会删除。要保留练习，修改仓库里的示例再重新运行。未运行 dev 时，可在[已激活的持久副本](../README.md#本地预览--local-preview)中单独执行 `nestix generate` 检查生成结果。

## 接入已有项目

排查自己的项目时，只复制 `trace` 和 `observe` 及其依赖，在 Listen 前用 `app.Use(trace)` 和 `app.UseInterceptors(observe)` 注册。保留现有认证逻辑。只记录阶段和是否出错，避免记录凭据或请求正文。
