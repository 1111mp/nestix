# 01 · Hello World

从仓库根目录打开新终端，可选用 `cd examples/01-hello-world && go test ./...` 单独验证控制器。只需 Go 1.26.4+。[单测](controller_test.go) 直接调用 Hello，不会启动 HTTP 服务。

1. [入口](main.go) 把 `AppModule` 交给 `nestix.New`，设置全局前缀 `/api` 并监听 8080。
2. [根模块](app.module.go) 用 `Controllers: []any{Controller{}}` 注册本包控制器。空结构体是类型标记，生成器会创建返回 `*Controller` 的构造函数。这里没有子模块，无需 Imports。
3. [控制器](controller.go) 的 `@Controller /hello` 与 `@GET /world` 定义路由。CLI 生成的 `.nestix/generated/assembly.go` 把 `/hello/world` 绑定到 Hello，启动时再加全局前缀。

[go.mod](go.mod) 直接依赖 Nestix。Gin 和 Fx 由框架引入，Go 会在 go.mod 中列出相关间接依赖。

## 运行

先按[示例索引](../README.md)准备本地预览 CLI。在已激活的终端从 `~/nestix-examples` 运行以下命令。按 Ctrl+C 停止。

~~~sh
cd examples/01-hello-world
nestix dev
~~~

另开终端请求，预期 HTTP 200。

~~~sh
curl -i http://127.0.0.1:8080/api/hello/world
# "Hello, World!"
~~~

## 动手验证

在示例副本中，在 `app.module.go` 中只删除 `Controllers` 这一行，保留控制器注解。任选一种方式验证，完成后恢复原代码并保存。

- **热更新**　保持 `nestix dev` 运行，保存修改。等服务重启成功后，再次请求 `/api/hello/world` 会返回 404。直接调用 Hello 的[单测](controller_test.go) 仍能通过，因为它没有经过 HTTP 路由。
- **只检查装配**　未运行 dev 时，在副本根目录执行 `nestix generate`，检查生成文件中是否已移除 `/hello/world`。生成文件位于 `.nestix/generated/assembly.go`。

[阅读指南 · 第一步](../../docs/guides/first-steps.md)
