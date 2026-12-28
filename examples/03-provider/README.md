# 03 · 显式注册服务

把问候逻辑从控制器移到 [Service](service.go)。

[根模块](app.module.go) 的 `Providers` 列出 `Service{}`，`Controllers` 列出 `Controller{}`。生成器为前者创建 `*Service`，再按类型填入[控制器](controller.go) 中标了 `inject:""` 的 Service 字段。只有控制器提供 HTTP 路由。

## 运行

先按[示例索引](../README.md)准备本地预览 CLI。在已激活的终端从 `~/nestix-examples` 运行以下命令。按 Ctrl+C 停止。

~~~sh
cd examples/03-provider
nestix dev
~~~

另开终端请求，预期 HTTP 200。

~~~sh
curl -i http://127.0.0.1:8080/api/hello/Ada
# "Hello, Ada!"
~~~

## 动手验证

在示例副本中，在 `app.module.go` 中删除 `Providers` 这一行。任选一种方式验证，完成后恢复原代码并保存。

- **热更新**　保持 `nestix dev` 运行，保存修改。终端会提示缺少 Service 依赖。[单测](controller_test.go) 直接传入服务，无法验证模块注册。若旧服务仍在运行，请求仍会返回旧结果。
- **只检查装配**　未运行 dev 时，在副本根目录执行 `nestix generate`，复查缺少依赖的诊断。修复后可运行 `nestix test` 验证。

[阅读指南 · 服务与 Provider](../../docs/guides/providers.md)
