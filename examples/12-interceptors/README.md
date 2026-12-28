# 12 · 统一成功响应

控制器只返回问候语，客户端却需要带 data 字段的对象。用拦截器集中完成转换。

[逐步教程](../../docs/guides/interceptors.md) · [控制器](controller.go) · [模块](app.module.go) · [入口](main.go)

先读 [interceptor.go](interceptor.go)。调用 `next()` 时才会执行后续拦截器、绑定校验和控制器。先判断 err，失败就原样交还，避免把错误包装成成功数据。成功时用 map 增加 data 字段，最后由框架统一编码成 JSON。

在入口用 UseInterceptorsFor 选择要转换的接口。注册路径是控制器路径和方法路径的组合，客户端请求才包含 /api 和实际姓名。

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

## 比较注册方式

沿用这个示例，在临时副本中按[三个接口的对照练习](../../docs/guides/interceptors.md#用三个接口看作用范围)添加 Ping 和 Live，分别试方法、控制器和全局注册。接着练习[模块注入](../../docs/guides/interceptors.md#用模块提供的配置包装响应)。

## 动手改一次

暂时删除注册行，响应会变回 "Hello, Ada!"。恢复后将 data 改为 result，确认控制器无需改动。

运行时修改终端显示的临时副本，保存后 dev 会自动热更新。退出后副本会删除。要保留练习，修改仓库里的示例再重新运行。未运行 dev 时，可在[已激活的持久副本](../README.md#本地预览--local-preview)中单独执行 `nestix generate` 检查生成结果。

## 接入已有项目

复制 `interceptor.go` 到入口所在包。在 Listen 前加 `app.UseInterceptorsFor("GET", "/hello/:name", wrap)`，换成目标方法和不含全局前缀的路径模板。若所有接口都遵循同一种响应格式，改用 `app.UseInterceptors(wrap)`。只选一种，否则结果会嵌套两层 data。
