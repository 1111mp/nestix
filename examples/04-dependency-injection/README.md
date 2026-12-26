# 04 · 字段注入与手写构造

03 的服务可以直接用零值。这里的服务有私有字段 prefix，由 [NewService](service.go) 设置初始值。

比较[根模块](app.module.go) 的两行注册。

- `Providers: []any{NewService}` 传入函数本身。框架调用它取得 `*Service`，不再对手写构造的返回值做字段注入。不要同时注册 `Service{}`。
- `Controllers: []any{Controller{}}` 仍由生成器构造。[控制器](controller.go) 保留 `inject:""`，得到上面创建的服务。

修改私有前缀，再观察返回值及[测试](controller_test.go)的变化。

## 运行

先按[示例索引](../README.md)准备本地预览 CLI。在已激活的终端从 `~/nestix-examples` 运行以下命令。按 Ctrl+C 停止。

~~~sh
cd examples/04-dependency-injection
nestix test
nestix build
nestix dev
~~~

另开终端请求，预期 HTTP 200。

~~~sh
curl -i http://127.0.0.1:8080/api/hello/Ada
# "Welcome, Ada!"
~~~
