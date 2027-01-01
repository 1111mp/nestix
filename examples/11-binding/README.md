# 11 · 检查 JSON 请求体

创建预览接口时，先确保请求里的姓名至少有两个字符。绑定负责把 JSON 填入 Go 字段，校验负责判断字段值能否使用。

[逐步教程](../../docs/guides/binding.md) · [控制器](controller.go) · [模块](app.module.go) · [入口](main.go)

在 [controller.go](controller.go) 的 Input 结构体里，`json:"name"` 对应客户端的键，`required` 拒绝空字符串，`min=2` 要求至少两个字符。字段必须导出。先试一个字符，再试 Ada，可以单独验证长度规则。

只需在 Controllers 列出控制器。绑定规则随方法的输入类型生效。客户端要向 /api/hello/preview 发送 POST 请求，浏览器地址栏发出的 GET 无法测试这个接口。

## 运行并验证

按[示例索引](../README.md)安装匹配的 CLI，在仓库根目录执行以下命令。按 Ctrl+C 停止。

~~~sh
cd examples/11-binding
nestix dev
~~~

另开终端执行。注释列出预期状态码和正文。

~~~sh
curl -i -H 'Content-Type: application/json' -d '{"name":"A"}' http://127.0.0.1:8080/api/hello/preview
# 400 {"code":"INVALID_ARGUMENT"}
curl -i -H 'Content-Type: application/json' -d '{"name":"Ada"}' http://127.0.0.1:8080/api/hello/preview
# 200 "Hello, Ada!"
~~~

## 动手改一次

把正文换成 {} 仍会得到 400。若得到 415，检查 Content-Type。要让一个字符也通过，把 min=2 改为 min=1 后重试。

保存 Go 文件后 dev 会自动热更新。停止服务后可执行 `nestix generate` 检查生成结果。

## 接入已有项目

把 `Input` 和 `Hello` 方法复制进自己的控制器文件，换成现有的接收者类型。给输入类型取业务名称，例如 `CreateGuestInput`，并同步修改方法参数。若已有同名 POST 路径，直接修改原方法。无需在 main 中安装额外的校验中间件。

无标签规则的 DTO 会跳过标签校验。自定义跨字段检查可实现顶层 DTO 的 Validate() error，在 Pipes 和标签校验之后自动执行。详细示例见[自定义输入校验](../../docs/guides/binding.md#自定义输入校验)。
