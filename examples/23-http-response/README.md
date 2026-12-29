# 创建资源并返回 201

[阅读教程](../../docs/guides/http-response.md) · [完整入口](main.go)

用 curl 查看状态行和 X-Result 响应头。移除 @HttpCode 后，同一 POST 默认返回 200。示例只演示响应，不保存数据。

在仓库根目录执行 `python3 examples/run.py 23-http-response` 可直接预览。另开终端执行以下命令。

```sh
curl -i -H 'Content-Type: application/json' -d '{}' http://localhost:8080/demo/check
```

预期状态码为 201，响应头 X-Result 为 created，JSON 正文为 `"created"`。运行中的 `nestix dev` 会在保存后自动重新生成并热更新。未启动开发服务时，可单独执行 `nestix generate`。
