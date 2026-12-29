# 读取请求快照

[阅读教程](../../docs/guides/execution-context.md) · [完整入口](main.go)

读取请求头中的追踪编号。修改请求头再试一次，观察返回值变化。追踪编号只用于关联日志，不能作为身份证明。

在仓库根目录执行 `python3 examples/run.py 19-execution-context` 可直接预览。另开终端执行以下命令。

```sh
curl -i -H "X-Trace: abc" http://localhost:8080/demo/check
```

预期状态码为 200，JSON 正文为 `"abc"`。运行中的 `nestix dev` 会在保存后自动重新生成并热更新。未启动开发服务时，可单独执行 `nestix generate`。
