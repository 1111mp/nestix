# 15 · 让初始化失败阻止启动

如果只想读取环境变量，请先看[应用配置](../../docs/guides/app-config.md)。这里用语言选择模拟一个可能失败的初始化操作。服务只支持英语和法语。若部署时填错语言，希望应用在接收请求前就给出诊断。

[逐步教程](../../docs/guides/provider-errors.md) · [控制器](controller.go) · [模块](app.module.go) · [入口](main.go)

先读 [greeting.go](greeting.go)。先处理未配置和支持的语言。其他值返回 nil 和一条能指导修复的错误。不要在构造函数里调用 log.Fatal，这样测试可以直接调用它并检查错误，进程退出留给入口处理。

模块登记 NewGreeting 这个函数。控制器依赖它的结果，启动时会触发构造。入口检查 Listen 返回的错误，所以即使端口没有开启，你仍能在终端看到诊断。

## 运行并验证

在 Nestix 仓库根目录执行（macOS / Linux，Go 1.26.4+、Python 3.10+、curl）。首次运行需要下载依赖。一次只启动一个示例，看到 Ready 后保留终端。

~~~sh
python3 examples/run.py 15-provider-errors
~~~

另开终端执行。注释列出预期状态码和正文。

~~~sh
curl -i http://127.0.0.1:8080/api/hello/Ada
# 200 "Hello, Ada!"
~~~

## 动手改一次

停止后用 HELLO_LANGUAGE=es 启动。查看错误末尾的 `HELLO_LANGUAGE must be en or fr`，这就是 NewGreeting 返回的原因。此时端口没有监听。换成 fr 再启动，预期 "Bonjour, Ada!"。若仍收到旧响应，检查是否有另一个进程占用 8080。

每次先按 Ctrl+C 停止前一个进程。第一条演示启动失败，第二条用于恢复后重试上面的请求。

~~~sh
HELLO_LANGUAGE=es python3 examples/run.py 15-provider-errors
HELLO_LANGUAGE=fr python3 examples/run.py 15-provider-errors
~~~

运行时修改终端显示的临时副本，保存后 dev 会自动热更新。退出后副本会删除。要保留练习，修改仓库里的示例再重新运行。未运行 dev 时，可在[已激活的持久副本](../README.md#本地预览--local-preview)中单独执行 `nestix generate` 检查生成结果。

## 接入已有项目

复制 `greeting.go` 到业务模块，在 `Providers` 注册 `NewGreeting`，再把 `Greeting *Greeting` 字段和注入标签加到使用方。移除同类型的自动构造注册。将语言判断替换为自己的初始化操作，失败时返回具体原因，避免把密码或连接串写进错误。
