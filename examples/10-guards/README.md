# 10 · 保护一个接口

Guard 决定请求能否进入业务。让带演示令牌的访客通过，其他人收到 401。

[逐步教程](../../docs/guides/guards.md) · [完整代码](main.go)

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

## 动手改一次

把 demo 改为 guest，应收到 401。若无凭据也能成功，先检查注解是否紧贴方法，以及保存后开发服务是否成功重启。

运行时修改终端显示的临时副本，保存后 dev 会自动热更新。退出后副本会删除。要保留练习，修改仓库里的示例再重新运行。未运行 dev 时，可在[已激活的持久副本](../README.md#本地预览--local-preview)中单独执行 `nestix generate` 检查生成结果。

## 读懂 main.go

1. 给 TokenGuard 实现 CanActivate。读取唯一的 Authorization 头。成功时返回原上下文，失败时返回带状态码的错误。固定字符串只用于本地教学，真实应用需验证凭据来源、有效期和权限。
2. 将 TokenGuard{} 加入模块 Providers，再把 @UseGuards TokenGuard 放在目标方法上。移到 Controller 注解旁可保护整个控制器。只注册 Provider 不会自动保护接口。
