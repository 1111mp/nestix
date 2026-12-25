# 01 · Hello World

启动最小应用，返回一个 JSON 字符串。

[入口](main.go) 将根模块交给 ginapp.New，设置 /api 前缀并监听 8080。[根模块](app.module.go) 启用发现，[控制器](controller.go) 把 /hello 与 /world 拼成完整接口。试着修改返回值并保存，观察自动重编译。

## 运行

先按[示例索引](../README.md)准备本地预览 CLI。在仓库根目录、已激活的终端运行以下命令。按 Ctrl+C 停止。

~~~sh
cd examples/01-hello-world
ginapp test
ginapp build
ginapp dev
~~~

另开终端请求，预期 HTTP 200。

~~~sh
curl -i http://127.0.0.1:8080/api/hello/world
# "Hello, World!"
~~~
