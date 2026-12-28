# 18 · HTTP 异常过滤器

在仓库根目录执行 `python3 examples/run.py 18-filters`，脚本会在临时副本中启动 `nestix dev`。另开终端执行 `curl -i http://localhost:8080/orders/duplicate`，应得到 409 和 `{"code":"DUPLICATE"}`。

在 [app.module.go](app.module.go) 查看方法、控制器和模块全局过滤器，在 [main.go](main.go) 查看应用实例。按照[教程](../../docs/guides/filters.md)交换声明顺序并检查错误脱敏。

## 跟踪一次请求

本示例没有默认的 `/api` 前缀。依次访问以下路径，观察哪个过滤器接手。

| 路径 | 最终处理者 | HTTP | 响应 |
| --- | --- | --- | --- |
| `/orders/ok` | 控制器正常返回 | 200 | `"ok"` |
| `/orders/duplicate` | 方法级 MethodFilter | 409 | `DUPLICATE` |
| `/orders/locked` | 控制器级 OrderFilter | 409 | `ORDER_LOCKED` |
| `/orders/other` | 模块注册的全局过滤器 | 409 | `CONFLICT` |
| `/orders/unknown` | 框架默认处理 | 500 | `INTERNAL` |
| `/orders/panic` | 入口注册的全局过滤器 | 500 | `REQUEST_FAILED` |

两个局部过滤器都能匹配 duplicate，以便观察优先级。要修改代码做实验，请把两个 Go 文件复制到新项目并运行 `nestix dev`。仓库脚本运行的是临时副本，修改仓库原文件不会触发该副本热更新。
