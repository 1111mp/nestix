# 18 · HTTP 异常过滤器

在仓库根目录执行 `python3 examples/run.py 18-filters`，脚本会在临时副本中启动 `nestix dev`。另开终端执行 `curl -i http://localhost:8080/orders/duplicate`，应得到 409 和 `{"code":"DUPLICATE"}`。

在 [app.module.go](app.module.go) 查看方法、控制器和模块全局过滤器，在 [main.go](main.go) 查看应用实例。按照[教程](../../docs/guides/filters.md)交换声明顺序并检查错误脱敏。
