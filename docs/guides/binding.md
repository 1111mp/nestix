# 混合参数绑定

## 检查 JSON 请求体

创建预览接口时，先确保请求里的姓名至少有两个字符。绑定负责把 JSON 填入 Go 字段，校验负责判断字段值能否使用。

[示例 11](../../examples/11-binding/README.md) · [完整 main.go](../../examples/11-binding/main.go) · [所有指南](README.md)

## 第一步，编写处理逻辑

在 Input 中导出 Name，用 json 指定外部字段名。required 拒绝空值，min=2 拒绝过短的字符串。

下面两段依次组成同一个 `main.go`。示例已经包含完整代码，可以直接运行。

~~~go
package main

import (
	"context"
	"github.com/1111mp/nestix"
	"log"
)

// @Controller /hello
type Controller struct{}
type Input struct {
	Name string `json:"name" binding:"required,min=2"`
}

// @POST /preview
func (c *Controller) Hello(_ context.Context, in Input) (string, error) {
	return "Hello, " + in.Name + "!", nil
}
~~~

## 第二步，接入应用

把 Input 作为控制器方法的第二个参数，用 @POST /preview 声明路由。校验通过后直接读取 in.Name，无需在方法里自行解析 JSON。

~~~go
var AppModule = nestix.Module{
	Controllers: []any{Controller{}},
}

func main() {
	app := nestix.New(AppModule)
	app.SetGlobalPrefix("/api")

	if err := app.Listen(":8080"); err != nil {
		log.Fatal(err)
	}
}
~~~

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

运行时修改终端显示的临时副本，保存后 dev 会自动热更新。退出后副本会删除。要保留练习，修改仓库里的示例再重新运行。未运行 dev 时，可在[已激活的持久副本](../../examples/README.md#本地预览--local-preview)中单独执行 `nestix generate` 检查生成结果。

## 一个 DTO 接收三种来源

下面是扩展写法。假设要更新任务，路径提供 ID，查询参数控制预览，正文提供标题。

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

Nestix 在 DTO 上声明来源和约束，没有逐参数注册自定义 Pipe 的步骤。在使用此 DTO 的接口传入 `?dryRun=abc`，应得到 400 INVALID_ARGUMENT。此时控制器不会执行，已进入的拦截器能从 `next()` 收到错误，先检查字段类型和原始输入。

返回[请求生命周期](request-lifecycle.md) · [应用开发指南](README.md)

---

[指南目录](README.md) · 上一篇 [异常处理](errors.md) · 下一篇 [守卫](guards.md)
