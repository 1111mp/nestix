# 14 · 从环境变量读取问候语

让不同环境使用不同问候语。启动时读取一次配置，控制器只使用已经校验过的 Settings。

[逐步教程](../../docs/guides/app-config.md) · [控制器](controller.go) · [模块](app.module.go) · [入口](main.go)

先读 [settings.go](settings.go)。字段名 Prefix 给 Go 代码用，env 标签给部署者用。只有变量不存在时才会采用 default。读取到空字符串时，required 会拒绝这个值。NewSettings 把加载结果和错误一起交回应用。

把函数本身放进 Providers。框架提供 lookup 并调用它，不需要自己构造 Lookup，也不用同时注册 Settings{}。

## 运行并验证

在 Nestix 仓库根目录执行（macOS / Linux，Go 1.26.4+、Python 3.10+、curl）。首次运行需要下载依赖。一次只启动一个示例，看到 Ready 后保留终端。

~~~sh
python3 examples/run.py 14-app-config
~~~

另开终端执行。注释列出预期状态码和正文。

~~~sh
curl -i http://127.0.0.1:8080/api/hello/Ada
# 200 "Hello, Ada!"
~~~

## 动手改一次

停止后用 HELLO_PREFIX=Hola 重新启动，预期 "Hola, Ada!"。显式传空值会触发 required，删除变量可恢复默认值。修改环境变量后需要重启进程。

每次先按 Ctrl+C 停止前一个进程。第一条演示启动失败，第二条用于恢复后重试上面的请求。

~~~sh
HELLO_PREFIX='' python3 examples/run.py 14-app-config
HELLO_PREFIX=Hola python3 examples/run.py 14-app-config
~~~

运行时修改终端显示的临时副本，保存后 dev 会自动热更新。退出后副本会删除。要保留练习，修改仓库里的示例再重新运行。未运行 dev 时，可在[已激活的持久副本](../README.md#本地预览--local-preview)中单独执行 `nestix generate` 检查生成结果。

## 接入已有项目

把 `settings.go` 放入业务模块所在包，在该模块的 `Providers` 追加 `NewSettings`。把示例中的 Settings 字段连同标签复制给需要配置的控制器或服务。环境变量由启动进程提供，不用写进 nestix.yaml。
