# 声明布尔注解

[阅读教程](../../docs/guides/decorators.md) · [完整入口](main.go)

先用 @Decorator 声明键，再用 @Featured 标记方法。改成 @Featured false 后重试。这里仅展示标记，授权仍需 Guard。

在仓库根目录执行 `python3 examples/run.py 21-decorators` 可直接预览。另开终端执行以下命令。

```sh
curl -i  http://localhost:8080/demo/check
```

预期状态码为 200，JSON 正文为 `true`。运行中的 `nestix dev` 会在保存后自动重新生成并热更新。未启动开发服务时，可单独执行 `nestix generate`。
