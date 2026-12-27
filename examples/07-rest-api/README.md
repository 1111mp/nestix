# 07 · 内存任务 API

回到单模块。[根模块](app.module.go) 使用 05 的 `@Discover` 注册本包的 Controller 和 Store，无需跨模块导出。用同一个资源练习新增、列表、详情、更新和删除，无需数据库。热更新和重启都会清空数据。

[控制器](controller.go) 在相同路径上按 HTTP 方法分发。POST 和 PUT 接收 JSON 对象，标题必填且最多 120 个字符。PUT 从路径取 ID，从查询参数取可选的 `dryRun`，两者均用 `json:"-"` 排除正文赋值。传入 `dryRun=true` 只预览新标题，省略或传入 `false` 时保存。详见[混合绑定](../../docs/guides/binding.md)。路径参数格式错误返回 400，资源不存在返回 404。[Store](store.go) 通过字段注入共享，用读写锁保护 map，列表按 ID 排序。示例没有认证，仅供本地练习。

## 运行

按[示例索引](../README.md)准备本地预览 CLI。在已激活的终端从 `~/nestix-examples` 执行，按 Ctrl+C 停止。

~~~sh
cd examples/07-rest-api
nestix dev
~~~

在新进程启动后，另开终端按顺序运行。每条命令下方是预期状态和正文。

~~~sh
url=http://127.0.0.1:8080/api/tasks
curl -i -H 'Content-Type: application/json' -d '{"title":"read"}' "$url"
# 200 {"id":1,"title":"read"}
curl -i "$url"
# 200 [{"id":1,"title":"read"}]
curl -i "$url/1"
# 200 {"id":1,"title":"read"}
curl -i -X PUT -H 'Content-Type: application/json' -d '{"title":"preview"}' "$url/1?dryRun=true"
# 200 {"id":1,"title":"preview"}
curl -i "$url/1"
# 200 {"id":1,"title":"read"}
curl -i -X PUT -H 'Content-Type: application/json' -d '{"title":"write"}' "$url/1"
# 200 {"id":1,"title":"write"}
curl -i -X DELETE "$url/1"
# 200 {"id":1,"title":"write"}
curl -i "$url/1"
# 404 {"code":"TASK_NOT_FOUND"}
curl -i -H 'Content-Type: application/json' -d '{}' "$url"
# 400 {"code":"INVALID_ARGUMENT"}
~~~

最后一次查询命中了控制器，业务 404 返回 JSON。请求不存在的路径（例如 `/api/unknown`）时，Gin 返回纯文本 `404 page not found`。要在应用入口统一转换业务错误，见[错误处理指南](../../docs/guides/errors.md)。

## 动手验证

在示例副本中，将 `controller.go` 中的 `@GET /tasks` 改为 `@GET /todos`，保留其他注解。任选一种方式验证，完成后恢复原代码并保存。

- **热更新**　保持 `nestix dev` 运行，保存修改。等服务重启成功后，请求 `GET /api/todos` 应返回空列表。重启会清空内存数据。
- **只检查装配**　未运行 dev 时，在副本根目录执行 `nestix generate`，查看生成文件中的列表路由，确认其他方法的路径保持不变。生成文件位于 `.nestix/generated/assembly.go`。
