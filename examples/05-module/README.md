# 05 · 业务模块与自动发现

把 03 的问候功能移到 greetings 包。现在有两个模块，组件注册和模块接入分别声明。

1. 在 [greetings.Module](internal/greetings/module.go) 上写 `// @Discover`。执行 `nestix generate` 时，编译器只检查该模块所在包参与构建的非测试文件，按 `@Provider` 和 `@Controller` 找到 [Service](internal/greetings/service.go) 和 [Controller](internal/greetings/controller.go)，生成构造函数及路由注册。效果对应 03 的两份显式列表。不要重复列出同一类型。
2. [根模块](app.module.go) 通过 `Imports` 接入 greetings.Module。发现不会递归扫描子目录或导入别的模块。仅写 Go import 也不会接入业务模块。
3. 查看 `.nestix/generated/assembly.go` 中的 `/hello/:name`。移除发现注解再生成，路由会消失。此处服务仅供模块内使用，下一例通过 Exports 对外提供接口。

## 运行

先按[示例索引](../README.md)准备本地预览 CLI。在已激活的终端从 `~/nestix-examples` 运行以下命令。按 Ctrl+C 停止。

~~~sh
cd examples/05-module
nestix test
nestix build
nestix dev
~~~

另开终端请求，预期 HTTP 200。

~~~sh
curl -i http://127.0.0.1:8080/api/hello/Ada
# "Hello, Ada!"
~~~
