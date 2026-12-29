# 用方法策略覆盖控制器策略

[阅读教程](../../docs/guides/metadata.md) · [完整入口](main.go)

在模块注册 Policy，注入 Reflector。先查方法，再查控制器。删除第二个 On 调用后重试，结果会变为 team。

在仓库根目录执行 `python3 examples/run.py 20-metadata` 可直接预览。另开终端执行以下命令。

```sh
curl -i  http://localhost:8080/demo/check
```

预期状态码为 200，JSON 正文为 `"owner"`。运行中的 `nestix dev` 会在保存后自动重新生成并热更新。未启动开发服务时，可单独执行 `nestix generate`。
