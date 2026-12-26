# 03 · 显式注册服务

把问候逻辑从控制器移到 [Service](service.go)。

[根模块](app.module.go) 的 `Providers` 列出 `Service{}`，`Controllers` 列出 `Controller{}`。生成器为前者创建 `*Service`，再按类型填入[控制器](controller.go) 中标了 `inject:""` 的 Service 字段。只有控制器提供 HTTP 路由。

在副本中移除 Providers 这一行，再执行 `nestix generate`，观察缺少依赖的诊断。[单测](controller_test.go) 则直接为控制器传入服务。

## 运行

先按[示例索引](../README.md)准备本地预览 CLI。在已激活的终端从 `~/nestix-examples` 运行以下命令。按 Ctrl+C 停止。

~~~sh
cd examples/03-provider
nestix test
nestix build
nestix dev
~~~

另开终端请求，预期 HTTP 200。

~~~sh
curl -i http://127.0.0.1:8080/api/hello/Ada
# "Hello, Ada!"
~~~
