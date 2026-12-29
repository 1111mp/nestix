# 验证请求复用和瞬态隔离

[阅读教程](../../docs/guides/injection-scopes.md) · [完整入口](main.go)

两个服务都注入同一个请求对象，各自获得独立的瞬态对象。控制器因依赖请求对象自动转为请求级。将编号改为 B 再请求，结果应为 B。若两种实例关系有误，示例返回 500。

在仓库根目录执行 `python3 examples/run.py 24-injection-scopes` 可直接预览。另开终端执行以下命令。

```sh
curl -i -H "X-ID: A" http://localhost:8080/demo/check
```

预期状态码为 200，JSON 正文为 `"A"`。运行中的 `nestix dev` 会在保存后自动重新生成并热更新。未启动开发服务时，可单独执行 `nestix generate`。
