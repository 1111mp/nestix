# 12 · 统一成功响应

控制器只返回问候语，客户端却需要带 data 字段的对象。用拦截器集中完成转换。

[逐步教程](../../docs/guides/interceptors.md) · [完整代码](main.go)

## 运行并验证

在 Nestix 仓库根目录执行（macOS / Linux，Go 1.26.4+、Python 3.10+、curl）。首次运行需要下载依赖。一次只启动一个示例，看到 Ready 后保留终端。

~~~sh
python3 examples/run.py 12-interceptors
~~~

另开终端执行。注释列出预期状态码和正文。

~~~sh
curl -i http://127.0.0.1:8080/api/hello/Ada
# 200 {"data":"Hello, Ada!"}
~~~

## 动手改一次

暂时删除注册行，响应会变回 "Hello, Ada!"。恢复后将 data 改为 result，确认控制器无需改动。

运行时修改终端显示的临时副本，保存后 dev 会自动热更新。退出后副本会删除。要保留练习，修改仓库里的示例再重新运行。未运行 dev 时，可在[已激活的持久副本](../README.md#本地预览--local-preview)中单独执行 `nestix generate` 检查生成结果。

## 读懂 main.go

1. 写一个接收 route.Next 的函数。调用 next() 取得结果，先原样返回错误，再包装成功值。若遗漏 next()，参数校验和控制器都不会执行。
2. 在 Listen 前用 UseInterceptorsFor 指定接口。想覆盖整个应用，把这一行替换成 app.UseInterceptors(wrap)。同时注册两次会产生两层 data。
