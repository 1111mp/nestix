# 01 · Hello World

从仓库根目录打开新终端，先执行 `cd examples/01-hello-world` 和 `go test ./...`。只需 Go 1.26.4+。[单测](controller_test.go) 直接调用 Hello，不会启动 HTTP 服务。

1. [入口](main.go) 把 `AppModule` 交给 `nestix.New`，设置全局前缀 `/api` 并监听 8080。
2. [根模块](app.module.go) 用 `Controllers: []any{Controller{}}` 注册本包控制器。空结构体是类型标记，生成器会创建返回 `*Controller` 的构造函数。这里没有子模块，无需 Imports。
3. [控制器](controller.go) 的 `@Controller /hello` 与 `@GET /world` 定义路由。CLI 生成的 `.nestix/generated/assembly.go` 把 `/hello/world` 绑定到 Hello，启动时再加全局前缀。

试着在副本里只删除 Controllers 这一行，保留注解并重新执行 `nestix generate`。生成文件中的路由会消失，直接调用方法的单测仍能通过。

[go.mod](go.mod) 直接依赖 Nestix。Gin 和 Fx 带来的间接依赖、产物大小及可选精简方式见[最小应用实测](../../docs/reports/hello-world.md)。

## 运行

先按[示例索引](../README.md)准备本地预览 CLI。在已激活的终端从 `~/nestix-examples` 运行以下命令。按 Ctrl+C 停止。

~~~sh
cd examples/01-hello-world
nestix test
nestix build
nestix dev
~~~

另开终端请求，预期 HTTP 200。

~~~sh
curl -i http://127.0.0.1:8080/api/hello/world
# "Hello, World!"
~~~
