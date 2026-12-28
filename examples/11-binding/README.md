# 11 · 检查 JSON 请求体

创建预览接口时，先确保请求里的姓名至少有两个字符。绑定负责把 JSON 填入 Go 字段，校验负责判断字段值能否使用。

[逐步教程](../../docs/guides/binding.md) · [完整代码](main.go)

## 运行并验证

在 Nestix 仓库根目录执行（macOS / Linux，Go 1.26.4+、Python 3.10+、curl）。首次运行需要下载依赖。一次只启动一个示例，看到 Ready 后保留终端。

~~~sh
python3 examples/run.py 11-binding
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

运行时修改终端显示的临时副本，保存后 dev 会自动热更新。退出后副本会删除。要保留练习，修改仓库里的示例再重新运行。未运行 dev 时，可在[已激活的持久副本](../README.md#本地预览--local-preview)中单独执行 `nestix generate` 检查生成结果。

## 读懂 main.go

1. 在 Input 中导出 Name，用 json 指定外部字段名。required 拒绝空值，min=2 拒绝过短的字符串。
2. 把 Input 作为控制器方法的第二个参数，用 @POST /preview 声明路由。校验通过后直接读取 in.Name，无需在方法里自行解析 JSON。
