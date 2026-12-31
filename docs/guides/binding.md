# 混合参数绑定

## 接收一段 JSON，拒绝缺失或过短的姓名

客户端提交 `{"name":"Ada"}`。控制器需要一个可以直接使用的 Go 字符串。绑定负责从 JSON 中找到 name 并填入字段，校验负责判断填入的值能不能用。两步都成功才会调用方法，所以业务代码不用再次解析请求体。

[完整项目](../../examples/11-binding/README.md) · [接入已有项目](#接入已有项目)

## 创建练习项目

准备 Go 1.26.4 或更高版本，确保 Go 安装的命令在 PATH 中。以下命令在存放项目的目录执行。每章使用独立目录，已安装相同版本的 CLI 可跳过第一行。

~~~sh
go install github.com/1111mp/nestix/cmd/nestix@v0.3.0
nestix new lesson11
cd lesson11
~~~

下面的路径相对于这个新目录。已有文件用整段代码替换，新文件按标题创建。保留脚手架生成的 go.mod、go.sum 和 nestix.yaml。

## 定义接收请求的方法

### 新建 `controller.go`

在下面的结构体里，`json:"name"` 对应客户端的键，`required` 拒绝空字符串，`min=2` 要求至少两个字符。字段必须导出。先试一个字符，再试 Ada，可以单独验证长度规则。

~~~go
package main

import (
	"context"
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

## 把功能接到应用里

只需在 Controllers 列出控制器。绑定规则随方法的输入类型生效。客户端要向 /api/hello/preview 发送 POST 请求，浏览器地址栏发出的 GET 无法测试这个接口。

### 替换 `app.module.go`

~~~go
package main

import (
	"github.com/1111mp/nestix"
)

var AppModule = nestix.Module{
	Controllers: []any{Controller{}},
}
~~~

### 替换 `main.go`

~~~go
package main

import (
	"log"

	"github.com/1111mp/nestix"
)

func main() {
	app := nestix.New(AppModule)
	app.SetGlobalPrefix("/api")

	if err := app.Listen(":8080"); err != nil {
		log.Fatal(err)
	}
}
~~~

## 运行并验证

在项目根目录启动服务。如果上一章还在运行，先在原终端按 Ctrl+C 释放 8080 端口。

~~~sh
nestix dev
~~~

看到 Ready 后保留这个终端，在第二个终端执行以下请求。注释给出预期状态码和正文。

~~~sh
curl -i -H 'Content-Type: application/json' -d '{"name":"A"}' http://127.0.0.1:8080/api/hello/preview
# 400 {"code":"INVALID_ARGUMENT"}
curl -i -H 'Content-Type: application/json' -d '{"name":"Ada"}' http://127.0.0.1:8080/api/hello/preview
# 200 "Hello, Ada!"
~~~

## 动手改一次

把正文换成 {} 仍会得到 400。若得到 415，检查 Content-Type。要让一个字符也通过，把 min=2 改为 min=1 后重试。

运行中的 `nestix dev` 会在保存源码后自动热更新。未运行 dev 时，可在项目根目录单独执行 `nestix generate` 检查生成结果，它不会启动 HTTP 服务。

## 接入已有项目

把 `Input` 和 `Hello` 方法复制进自己的控制器文件，换成现有的接收者类型。给输入类型取业务名称，例如 `CreateGuestInput`，并同步修改方法参数。若已有同名 POST 路径，直接修改原方法。无需在 main 中安装额外的校验中间件。

## 一个 DTO 接收三种来源

把下面整段追加到 controller.go 末尾，路径提供 ID，查询参数控制预览，正文提供标题。这里先把解析结果返回给调用者，方便核对，不执行写操作。

~~~go
type updateInput struct {
    ID     int    `uri:"id" json:"-" binding:"min=1"`
    Title  string `json:"title" binding:"required,max=120"`
    DryRun *bool  `query:"dryRun" json:"-"`
}

// @PUT /tasks/:id
func (*Controller) Update(_ context.Context, in updateInput) (map[string]any, error) {
    return map[string]any{"id": in.ID, "title": in.Title, "dryRun": in.DryRun}, nil
}
~~~

~~~sh
curl -i -X PUT -H 'Content-Type: application/json' -d '{"title":"Read"}' 'http://127.0.0.1:8080/api/hello/tasks/7?dryRun=false'
# 200 {"dryRun":false,"id":7,"title":"Read"}
~~~

1. POST 和 PUT 默认先解码 JSON 对象，要求 `Content-Type: application/json`，默认上限为 1 MiB（含）。GET 和 DELETE 跳过这一步。
2. 只有显式声明非空查询名的顶层导出字段接收查询参数。`query:"-"` 禁用查询绑定。`?Title=x` 无法替代正文中的标题。建议给查询字段加 `json:"-"`，以免 JSON 解码阶段因同名值类型不符而失败。
3. 路径参数最后绑定，覆盖同字段的 JSON 值。建议给路径字段也加 `json:"-"`。同一字段不能同时设置有效的 `query` 和 `uri`，生成时会报告文件和行号，关闭警告也会失败。
4. 全部绑定成功后，框架先执行已配置的 [Pipes](pipes.md)，再由 Gin 按 `binding` 标签校验一次。绑定或校验失败时不会调用控制器，默认响应见[错误处理](errors.md)。

查询字段支持基础类型、指针和切片。省略 `dryRun` 时指针为 `nil`，显式传入 `false` 时指针指向 `false`。对于 `Tags []string`，声明 `query:"tag" json:"-"` 后，`?tag=a&tag=b` 按顺序得到 `[]string{"a", "b"}`。嵌套对象不在首版支持范围。

## 配置 JSON 上限和无正文接口

在 `Listen` 前按需配置。以下示例假设已注册更新任务和发布任务两个接口，路径模板不含全局前缀。

~~~go
app.SetJSONBodyLimit(2 << 20)
app.SetJSONBodyLimitFor("PUT", "/tasks/:id", 64 << 10)
app.SkipBodyFor("POST", "/tasks/:id/publish")
~~~

更新任务最多读取 64 KiB，其他需要 JSON 的接口最多读取 2 MiB。上限以字节为单位，按实际读取量计算，包含首尾空白，分块传输也生效。超限返回 413。上限必须为正数，指定的路由必须存在且为 POST 或 PUT。同一路由不能同时跳过正文和单独设置上限，配置错误会导致启动失败。

发布任务只使用路径参数，例如输入为以下类型。

~~~go
type publishInput struct {
    ID string `uri:"id" json:"-" binding:"required"`
}
~~~

`SkipBodyFor` 让 Nestix 在绑定时完全忽略正文。此时无需发送 `{}` 或 Content-Type。即使客户端发送非法 JSON、错误媒体类型或超大正文，也不会因正文返回 400、415 或 413。需要拦截这些请求时请保留默认行为。JSON 上限只约束框架的 JSON 读取，不能限制中间件读取或整个连接的流量。

启动时只允许空结构体或每个导出字段均明确且仅指定一个 `query` 或 `uri` 来源的 DTO。字段的 `json` 标签只能省略或写成 `json:"-"`。含嵌入字段、实现自定义 JSON 或文本解码的 DTO 不可跳过。手写路由请用 `route.Of` 或 `route.Method` 提供类型信息。未配置跳过时，POST 和 PUT 即使使用空结构体也仍要求 JSON 对象。查询、路径、Pipe 和校验的顺序不变。

## 与 [NestJS Pipes](https://docs.nestjs.com/pipes) 对照

Nestix 在 DTO 上声明来源和约束，没有逐参数注册自定义 Pipe 的步骤。在使用此 DTO 的接口传入 `?dryRun=abc`，应得到 400 INVALID_ARGUMENT。此时控制器不会执行，已进入的拦截器能从 `next()` 收到错误，先检查字段类型和原始输入。

返回[请求生命周期](request-lifecycle.md) · [应用开发指南](README.md)

---

[指南目录](README.md) · 上一篇 [异常处理](errors.md) · 下一篇 [守卫](guards.md)
