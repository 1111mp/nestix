# 06 · 跨模块依赖

沿用 05 的包内发现，把称呼逻辑拆到 names 模块。根模块接入 greetings，由 greetings 声明它直接使用的 names。发现不会自动导出服务。

[names](internal/names/module.go) 导出 Formatter 接口。[greetings](internal/greetings/module.go) 直接导入 names.Module，[控制器](internal/greetings/controller.go) 只依赖接口。把字段改成 *names.Service 会触发可见性诊断，因为具体类型没有导出。

## 运行

先按[示例索引](../README.md)准备本地预览 CLI。在已激活的终端从 `~/nestix-examples` 运行以下命令。按 Ctrl+C 停止。

~~~sh
cd examples/06-multi-module
nestix test
nestix build
nestix dev
~~~

另开终端请求，预期 HTTP 200。

~~~sh
curl -i http://127.0.0.1:8080/api/hello/Ada
# "Hello, Dr. Ada!"
~~~
