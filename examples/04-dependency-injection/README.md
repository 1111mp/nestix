# 04 · 字段注入与手写构造

03 的服务可以直接用零值。这里的服务有私有字段 prefix，由 [NewService](service.go) 设置初始值。

比较[根模块](app.module.go) 的两行注册。

- `Providers: []any{NewSettings, NewService}` 注册两个函数。[NewSettings](service.go) 接收当前应用的环境读取函数并返回 (*Settings, error)，NewService 接收它并返回 `(*Service, error)`。只有构造成功才会注入服务。不要同时注册 `Service{}`。
- `Controllers: []any{Controller{}}` 仍由生成器构造。[控制器](controller.go) 保留 `inject:""`，得到上面创建的服务。

## 运行

先按[示例索引](../README.md)准备本地预览 CLI。在已激活的终端从 `~/nestix-examples` 运行以下命令。按 Ctrl+C 停止。

~~~sh
cd examples/04-dependency-injection
nestix dev
~~~

另开终端请求，预期 HTTP 200。

~~~sh
curl -i http://127.0.0.1:8080/api/hello/Ada
# "Welcome, Ada!"
~~~

## 验证启动失败

停止 dev，在 macOS 或 Linux 下任选一条命令单独运行。环境变量只对该命令生效，详见[应用配置](../../docs/guides/app-config.md)。

~~~sh
NESTIX_EXAMPLE_PREFIX='Hi, ' nestix dev
NESTIX_EXAMPLE_PREFIX='' nestix dev
NESTIX_EXAMPLE_PREFIX=' ' nestix dev
~~~

第一条返回 `"Hi, Ada!"`。第二条显式传入空值，NewSettings 在监听前报告 `config Prefix: required`。第三条传入空格，在 NewService 中触发 `greeting prefix is required`。生成阶段不执行构造函数。

## 动手验证

在示例副本中，把 `service.go` 中的 `Welcome, ` 改为 `Hi, `。任选一种方式验证，完成后恢复原代码并保存。

- **热更新**　保持 `nestix dev` 运行，保存修改。等服务重启成功后，再次请求应得到 `"Hi, Ada!"`。对照[测试](controller_test.go) 中的预期值。
- **只检查装配**　未运行 dev 时，在副本根目录执行 `nestix generate`，查看生成文件如何注册 NewService。前缀由构造函数决定，单独生成看不到响应变化。生成文件位于 `.nestix/generated/assembly.go`。

[阅读指南 · 依赖注入](../../docs/guides/dependency-injection.md)
