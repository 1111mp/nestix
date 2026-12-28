# 05 · 业务模块与自动发现

把 03 的问候功能移到 greetings 包。现在有两个模块，组件注册和模块接入分别声明。

1. 在 [greetings.Module](internal/greetings/module.go) 上写 `// @Discover`。生成装配时，编译器只检查该模块所在包参与构建的非测试文件，按 `@Provider` 和 `@Controller` 找到 [Service](internal/greetings/service.go) 和 [Controller](internal/greetings/controller.go)，生成构造函数及路由注册。效果对应 03 的两份显式列表。不要重复列出同一类型。
2. [根模块](app.module.go) 通过 `Imports` 接入 greetings.Module。发现不会递归扫描子目录或导入别的模块。仅写 Go import 也不会接入业务模块。
3. 此处服务仅供模块内使用，下一例通过 Exports 对外提供接口。

## 运行

先按[示例索引](../README.md)准备本地预览 CLI。在已激活的终端从 `~/nestix-examples` 运行以下命令。按 Ctrl+C 停止。

~~~sh
cd examples/05-module
nestix dev
~~~

另开终端请求，预期 HTTP 200。

~~~sh
curl -i http://127.0.0.1:8080/api/hello/Ada
# "Hello, Ada!"
~~~

## 动手验证

在示例副本中，只删除 `internal/greetings/module.go` 中的 `// @Discover`。任选一种方式验证，完成后恢复原代码并保存。

- **热更新**　保持 `nestix dev` 运行，保存修改。等服务重启成功后，再次请求 `/api/hello/Ada` 会返回 404。
- **只检查装配**　未运行 dev 时，在副本根目录执行 `nestix generate`，检查生成文件中是否已移除 `/hello/:name`。生成文件位于 `.nestix/generated/assembly.go`。

[阅读指南 · 模块](../../docs/guides/modules.md)
