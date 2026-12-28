# 16 · 定位请求在哪一步停止

同一个接口有时返回 401，有时返回 400。让中间件、Guard、拦截器和控制器分别打印日志，用三个请求定位原因。

[逐步教程](../../docs/guides/request-lifecycle.md) · [完整代码](main.go)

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

## 读懂 main.go

1. trace 用 c.Next() 包住整次处理。Guard 先检查演示令牌，observe 用 next() 包住校验和业务方法。控制器只在姓名长度达到两个字符时打印 controller。
2. 注册 trace 和 observe，把 TokenGuard 放进 Providers 并在方法上引用它。这里故意不打印令牌和请求体。
