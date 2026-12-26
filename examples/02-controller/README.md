# 02 · 控制器

沿用 01 的[显式注册](app.module.go)，把固定的 world 改为路径参数。

[控制器](controller.go) 的 `@Controller /hello` 与 `@GET /:name` 组合成路径。`uri:"name"` 把参数绑定到导出字段 Name。把 Ada 换成 Lin，响应会跟着变化。

## 运行

先按[示例索引](../README.md)准备本地预览 CLI。在已激活的终端从 `~/nestix-examples` 运行以下命令。按 Ctrl+C 停止。

~~~sh
cd examples/02-controller
nestix test
nestix build
nestix dev
~~~

另开终端请求，预期 HTTP 200。

~~~sh
curl -i http://127.0.0.1:8080/api/hello/Ada
# "Hello, Ada!"
~~~
