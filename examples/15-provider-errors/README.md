# 15 · 让初始化失败阻止启动

服务只支持英语和法语。若部署时填错语言，希望应用在接收请求前就给出诊断。

[逐步教程](../../docs/guides/provider-errors.md) · [完整代码](main.go)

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

停止后用 HELLO_LANGUAGE=es 启动，查看启动错误，此时没有可用接口。换成 fr 再启动，预期 "Bonjour, Ada!"。若仍收到旧响应，检查是否有另一个进程占用 8080。

每次先按 Ctrl+C 停止前一个进程。第一条演示启动失败，第二条用于恢复后重试上面的请求。

~~~sh
HELLO_LANGUAGE=es python3 examples/run.py 15-provider-errors
HELLO_LANGUAGE=fr python3 examples/run.py 15-provider-errors
~~~

运行时修改终端显示的临时副本，保存后 dev 会自动热更新。退出后副本会删除。要保留练习，修改仓库里的示例再重新运行。未运行 dev 时，可在[已激活的持久副本](../README.md#本地预览--local-preview)中单独执行 `nestix generate` 检查生成结果。

## 读懂 main.go

1. 让 NewGreeting 返回 (*Greeting, error)。支持的语言返回可用实例和 nil，其他值返回 nil 和可操作的错误，不要在构造函数中退出进程。
2. 把构造函数放入 Providers，控制器注入 *Greeting。入口检查 Listen 返回的错误，这样启动失败不会被忽略。
