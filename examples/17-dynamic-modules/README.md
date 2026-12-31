# 17 · 动态模块

在本目录执行 `nestix dev`。另开终端执行 `curl http://localhost:8080/api/hello/Ada`，默认返回 `"Hello, Ada!"`。

从 [greeting/module.go](greeting/module.go) 看两种注册方式，在 [app.module.go](app.module.go) 选择一种，再看 [控制器](hello/module.go) 如何注入客户端。[逐步教程](../../docs/guides/dynamic-modules.md)
