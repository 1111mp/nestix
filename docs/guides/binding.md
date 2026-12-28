# 混合参数绑定

在[任务示例](../../examples/07-rest-api/README.md)目录直接运行 `nestix dev`，另开终端执行以下命令。用新启动的服务创建第一条任务，再预览修改。

~~~sh
url=http://127.0.0.1:8080/api/tasks
curl -H 'Content-Type: application/json' -d '{"title":"read"}' "$url"
curl -X PUT -H 'Content-Type: application/json' -d '{"title":"preview"}' "$url/1?dryRun=true"
curl "$url/1"
~~~

PUT 返回 `{"id":1,"title":"preview"}`，最后一次 GET 仍返回 `{"id":1,"title":"read"}`。把查询参数换成 `dryRun=false` 或省略它即可保存修改。

## 一个 DTO 接收三种来源

~~~go
type updateInput struct {
    ID     int    `uri:"id" json:"-" binding:"min=1"`
    Title  string `json:"title" binding:"required,max=120"`
    DryRun *bool  `query:"dryRun" json:"-"`
}
~~~

1. POST 和 PUT 先解码 JSON 对象，要求 `Content-Type: application/json`，最多 1 MiB（含）。GET 和 DELETE 跳过这一步。
2. 只有显式声明非空查询名的顶层导出字段接收查询参数。`query:"-"` 禁用查询绑定。`?Title=x` 无法替代正文中的标题。建议给查询字段加 `json:"-"`，以免 JSON 解码阶段因同名值类型不符而失败。
3. 路径参数最后绑定，覆盖同字段的 JSON 值。建议给路径字段也加 `json:"-"`。同一字段不能同时设置有效的 `query` 和 `uri`，生成时会报告文件和行号，关闭警告也会失败。
4. 全部绑定成功后，Gin 按 `binding` 标签校验一次。绑定或校验失败时不会调用控制器，默认响应见[错误处理](errors.md)。

查询字段支持基础类型、指针和切片。省略 `dryRun` 时指针为 `nil`，显式传入 `false` 时指针指向 `false`。对于 `Tags []string`，声明 `query:"tag" json:"-"` 后，`?tag=a&tag=b` 按顺序得到 `[]string{"a", "b"}`。嵌套对象不在首版支持范围。

## 与 [NestJS Pipes](https://docs.nestjs.com/pipes) 对照

Nestix 在 DTO 上声明来源和约束，没有逐参数注册自定义 Pipe 的步骤。把上例改成 `?dryRun=abc`，应得到 400 INVALID_ARGUMENT。此时控制器不会执行，已进入的拦截器能从 `next()` 收到错误，先检查字段类型和原始输入。

返回[请求生命周期](request-lifecycle.md) · [应用开发指南](README.md)

---

[指南目录](README.md) · [上一篇 · 拦截器](interceptors.md) · [下一篇 · HTTP 错误处理](errors.md)
