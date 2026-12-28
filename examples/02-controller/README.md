# 02 · 控制器

沿用 01 的[显式注册](app.module.go)，把固定的 world 改为路径参数。

[控制器](controller.go) 的 `@Controller /hello` 与 `@GET /:name` 组合成路径。`uri:"name"` 把参数绑定到导出字段 Name。把 Ada 换成 Lin，响应会跟着变化。

## 运行

先按[示例索引](../README.md)准备本地预览 CLI。在已激活的终端从 `~/nestix-examples` 运行以下命令。按 Ctrl+C 停止。

~~~sh
cd examples/02-controller
nestix dev
~~~

另开终端请求，预期 HTTP 200。

~~~sh
curl -i http://127.0.0.1:8080/api/hello/Ada
# "Hello, Ada!"
~~~

## 动手验证

在示例副本中，将 `controller.go` 中的 `@GET /:name` 改为 `@GET /guest/:name`。任选一种方式验证，完成后恢复原代码并保存。

- **热更新**　保持 `nestix dev` 运行，保存修改。等服务重启成功后，把上面 curl 命令中的路径换成 `/api/hello/guest/Ada`，应返回原来的问候语。
- **只检查装配**　未运行 dev 时，在副本根目录执行 `nestix generate`，查看生成文件中的新路径 `/hello/guest/:name`。生成文件位于 `.nestix/generated/assembly.go`。

[阅读指南 · 控制器](../../docs/guides/controllers.md)
