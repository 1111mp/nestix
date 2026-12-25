# 03 · 服务发现

把问候逻辑从控制器移到服务。

[根模块](app.module.go) 的 @Discover 只扫描当前包。[Service](service.go) 由 @Provider 注册，控制器通过带 inject 标签的字段调用 Greet。移除 @Provider 后重新生成，可以看到缺少依赖的诊断。

## 运行

先按[示例索引](../README.md)准备本地预览 CLI。在仓库根目录、已激活的终端运行以下命令。按 Ctrl+C 停止。

~~~sh
cd examples/03-provider
ginapp test
ginapp build
ginapp dev
~~~

另开终端请求，预期 HTTP 200。

~~~sh
curl -i http://127.0.0.1:8080/api/hello/Ada
# "Hello, Ada!"
~~~
