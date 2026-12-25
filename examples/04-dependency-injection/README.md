# 04 · 字段注入与手写构造

为有私有初始值的服务手写构造，同时保留自动字段注入。

[根模块](app.module.go) 显式注册 [NewService](service.go)，由它设置私有 prefix。发现机制构造[控制器](controller.go)，将返回的 *Service 注入 Service 字段。不要再给 Service 添加 @Provider，否则会重复注册。

## 运行

先按[示例索引](../README.md)准备本地预览 CLI。在仓库根目录、已激活的终端运行以下命令。按 Ctrl+C 停止。

~~~sh
cd examples/04-dependency-injection
ginapp test
ginapp build
ginapp dev
~~~

另开终端请求，预期 HTTP 200。

~~~sh
curl -i http://127.0.0.1:8080/api/hello/Ada
# "Welcome, Ada!"
~~~
