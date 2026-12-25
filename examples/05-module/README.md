# 05 · 业务模块

将问候功能封装在独立包中。

[根模块](app.module.go) 通过 Imports 接入 [greetings.Module](internal/greetings/module.go)。发现只在 greetings 包内进行，服务留在本模块。移除 Imports 后，子模块的接口不会被注册。

## 运行

先按[示例索引](../README.md)准备本地预览 CLI。在仓库根目录、已激活的终端运行以下命令。按 Ctrl+C 停止。

~~~sh
cd examples/05-module
ginapp test
ginapp build
ginapp dev
~~~

另开终端请求，预期 HTTP 200。

~~~sh
curl -i http://127.0.0.1:8080/api/hello/Ada
# "Hello, Ada!"
~~~
