# 04 · 依赖注入

让 Service 负责问候，让 Formatter 负责排版。控制器只调用 Service，无需知道排版规则。依赖注入就是让使用方声明需要谁，由 Nestix 创建并填好这些字段。

[逐步教程](../../docs/guides/dependency-injection.md)

[service.go](service.go) · 先看 Greet 方法。它直接使用 s.Formatter。字段必须导出，类型写成指针，inject 空标签告诉 Nestix 按类型寻找提供者。

[controller.go](controller.go) · 访问 /hello/Ada 时，控制器取出路径中的 Ada，再把它交给 Greet。即使以后增加新的排版规则，控制器也不用改。

[app.module.go](app.module.go) · 将 Formatter 和 Service 都放进 Providers。字段标签说明谁需要它，模块登记说明从哪里获得它。Controller 单独放进 Controllers。

[main.go](main.go) · 全局前缀 /api 会加到每条路由前面。已有入口可以保留，下面给出练习项目的完整入口。

## 直接运行

在仓库根目录执行。脚本在临时副本中启动 nestix dev，按 Ctrl+C 退出。已有匹配的开发环境也可以在示例目录直接执行 `nestix dev`。

~~~sh
python3 examples/run.py 04-dependency-injection
~~~

~~~sh
curl -i http://127.0.0.1:8080/api/hello/Ada
# 200 "Welcome, Ada!"
~~~

把 Formatter.Welcome 中的 Welcome 改为 Hi，保存后再请求，预期得到 "Hi, Ada!"。如果生成时报缺少依赖，检查 Providers 是否遗漏 Formatter{}。
