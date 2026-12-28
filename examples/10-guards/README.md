# 10 · 保护一个接口

Guard 决定请求能否进入业务。让带演示令牌的访客通过，其他人收到 401。

[逐步教程](../../docs/guides/guards.md) · [控制器](controller.go) · [模块](app.module.go) · [入口](main.go)

先读 [guard.go](guard.go)。检查 Authorization 是否恰好出现一次，再比较完整值。缺失、重复或值错误都返回 401。通过时返回原来的 ctx，让下游保留请求的取消信号。若已经确认身份但没有权限，应返回 403。

同包的 TokenGuard 由方法注解自动创建，无需加入 Providers。控制器放入 Controllers。入口沿用脚手架的默认配置。

## 运行并验证

在 Nestix 仓库根目录执行（macOS / Linux，Go 1.26.4+、Python 3.10+、curl）。首次运行需要下载依赖。一次只启动一个示例，看到 Ready 后保留终端。

~~~sh
python3 examples/run.py 10-guards
~~~

另开终端执行。注释列出预期状态码和正文。

~~~sh
curl -i http://127.0.0.1:8080/api/hello/Ada
# 401 {"code":"UNAUTHORIZED"}
curl -i -H 'Authorization: Bearer demo' http://127.0.0.1:8080/api/hello/Ada
# 200 "Hello, Ada!"
~~~

## 比较注册方式

沿用这个示例，在临时副本中按[三个接口的对照练习](../../docs/guides/guards.md#用三个接口看作用范围)添加 Ping 和 Live，分别试方法、控制器和全局注册。接着练习[模块注入](../../docs/guides/guards.md#用模块注入配置并保护所有接口)。

## 动手改一次

把 demo 改为 guest，应收到 401。若无凭据也能成功，先检查注解是否紧贴方法，以及保存后开发服务是否成功重启。

运行时修改终端显示的临时副本，保存后 dev 会自动热更新。退出后副本会删除。要保留练习，修改仓库里的示例再重新运行。未运行 dev 时，可在[已激活的持久副本](../README.md#本地预览--local-preview)中单独执行 `nestix generate` 检查生成结果。

## 接入已有项目

将 `guard.go` 放到业务模块所在包，按包名修改首行。直接把 `// @UseGuards TokenGuard` 放到目标方法的 HTTP 注解下方。只注册 Provider 不会保护任何接口。若整个控制器都需要认证，把这条注解移到 `@Controller` 下方，避免重复检查。
