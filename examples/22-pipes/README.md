# 清理输入再校验

[阅读教程](../../docs/guides/pipes.md) · [完整入口](main.go)

绑定 JSON 后，Trim 去掉首尾空格。把名字改成纯空格，required 校验会返回 400 和 INVALID_ARGUMENT。

在仓库根目录执行 `python3 examples/run.py 22-pipes` 可直接预览。另开终端执行以下命令。

```sh
curl -i -H 'Content-Type: application/json' -d '{"name":" Ada "}' http://localhost:8080/demo/check
```

预期状态码为 200，JSON 正文为 `"Ada"`。运行中的 `nestix dev` 会在保存后自动重新生成并热更新。未启动开发服务时，可单独执行 `nestix generate`。
