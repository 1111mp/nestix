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

1. 输入类型存在显式有效的 `json` 标签时启用 JSON 对象解码，与 HTTP 方法无关，要求正文和 `Content-Type: application/json`，默认最多 1 MiB，可通过 app.SetBodyLimit 设置。没有 JSON 或 form 声明则完全不读取 Body，可通过执行上下文自行处理。JSON 启用后遵循标准 Go JSON 解码规则，无标签导出字段也可能被写入。仅声明自定义 UnmarshalJSON 方法不会自动启用正文绑定，需要显式 JSON 标签。匿名嵌入类型中的 JSON 声明也参与检测。
2. 只有显式声明非空查询名的顶层导出字段接收查询参数。`query:"-"` 禁用查询绑定。`?Title=x` 无法替代正文中的标题。建议给查询字段加 `json:"-"`，以免 JSON 解码阶段因同名值类型不符而失败。
3. 路径参数仅绑定显式 uri 标签，不再回退到 Go 字段名。路径参数最后绑定，覆盖同字段的 JSON 值。建议给路径字段也加 `json:"-"`。同一字段不能同时设置有效的 `query` 和 `uri`，生成时会报告文件和行号，关闭警告也会失败。
4. 全部绑定成功后，框架先执行已配置的 [Pipes](pipes.md)，再由框架独立的校验器按 `binding` 标签校验一次，并调用顶层 DTO 的 `Validate() error`（如有）。绑定或校验失败时不会调用控制器，默认响应见[错误处理](errors.md)。

查询字段支持基础类型、指针和切片。省略 `dryRun` 时指针为 `nil`，显式传入 `false` 时指针指向 `false`。对于 `Tags []string`，声明 `query:"tag" json:"-"` 后，`?tag=a&tag=b` 按顺序得到 `[]string{"a", "b"}`。嵌套对象不在首版支持范围。

## 与 [NestJS Pipes](https://docs.nestjs.com/pipes) 对照

Nestix 在 DTO 上声明来源和约束，没有逐参数注册自定义 Pipe 的步骤。在使用此 DTO 的接口传入 `?dryRun=abc`，应得到 400 INVALID_ARGUMENT。此时控制器不会执行，已进入的拦截器能从 `next()` 收到错误，先检查字段类型和原始输入。

返回[请求生命周期](request-lifecycle.md) · [应用开发指南](README.md)

---

[指南目录](README.md) · 上一篇 [异常处理](errors.md) · 下一篇 [守卫](guards.md)


## 自定义输入校验

框架按输入类型缓存校验计划。没有 binding 规则时跳过标签校验，嵌套结构中的规则也参与检测。每个应用使用独立的 go-playground validator 实例，继续识别 binding 标签，不读取 gin/binding.Validator，也不支持通过它注册规则。

自定义跨字段约束可以直接实现 route.Validator，无需额外注册。

```go
type SearchInput struct {
    Min int `query:"min" json:"-" binding:"gte=0"`
    Max int `query:"max" json:"-" binding:"gte=0"`
}

func (in *SearchInput) Validate() error {
    if in.Max < in.Min {
        return &route.Error{Status: 400, Code: "INVALID_RANGE"}
    }
    return nil
}
```

执行顺序为绑定、Pipes、标签校验、自定义 Validate、控制器。标签校验失败统一返回 400 INVALID_ARGUMENT。Validate 返回的错误沿拦截器、异常过滤器和应用错误映射处理，普通错误默认返回 500。只自动调用顶层输入的 Validate，嵌套对象的方法需要显式调用。方法可修改当前请求的 DTO，不应将它保存到共享组件中。数据库状态、权限等业务判断继续放在 Guard 或业务层。

这项变更不再支持通过 Gin 全局 validator 替换校验器或注册结构体级规则，自定义结构体约束应迁移到 DTO 的 Validate 方法。


## 配置请求体上限

在 Listen 前通过应用 API 设置字节数。例如允许最多 10 MiB 的 JSON 或 URL 编码表单正文。

```go
app := nestix.New(AppModule)
app.SetBodyLimit(10 << 20)
if err := app.Listen(":8080"); err != nil {
    log.Fatal(err)
}
```

默认值为 1 MiB，传入 0 恢复默认值，负数会在构建 HTTP handler 时返回配置错误。限制包含整个正文的字节数，包括空白；恰好等于上限允许通过，超过上限返回 413 BODY_TOO_LARGE。未知 Content-Length 的请求也按实际读取字节限制。

配置只作用于本应用的自动 JSON 和 URL 编码表单绑定，不限制没有正文来源声明的路由、自行读取的原始正文或上传。需要自定义读取时可使用 http.MaxBytesReader。配置在 handler 构建时固定，监听后修改不会影响现有 handler。


## 接收 URL 编码表单

使用显式 form 标签接收 application/x-www-form-urlencoded 正文，不需要额外注册解析器。只有顶层导出字段的非空 form 名称参与绑定，form:"-" 排除字段。正文表单不混入 URL 查询参数，也不使用 Gin 或中间件缓存的 Form、PostForm。

```go
type LoginInput struct {
    Username string `form:"username" binding:"required"`
    Password string `form:"password" binding:"required"`
}
```

同一接口可同时接受 JSON 和表单，为字段同时声明 json 和 form 标签即可。

```go
type UpdateInput struct {
    ID      int    `uri:"id" json:"-" form:"-"`
    Preview bool   `query:"preview" json:"-" form:"-"`
    Name    string `json:"name" form:"name" binding:"required"`
}
```

框架依据 Content-Type 选择其中一种正文格式，仅绑定一次，与 HTTP 方法无关。只有 form 声明的输入拒绝 JSON；只有 JSON 声明的输入拒绝表单。不支持的媒体类型返回 415，multipart/form-data 暂不支持自动绑定。

表单支持基础类型、指针和切片；重复键可绑定切片，标量取首个值。空表单产生零值，是否允许由后续校验决定。编码错误和类型转换失败返回 400 INVALID_ARGUMENT；超过 SetBodyLimit 的限制返回 413 BODY_TOO_LARGE。上限按完整编码后正文的字节数计算，包括百分号编码。绑定后继续执行 query、uri、Pipes、标签校验和顶层 Validate。

没有 JSON 或 form 声明时不读取正文，也不检查 Content-Type，可以通过 ExecutionFrom(ctx).Request() 自行处理。自行读取不受 SetBodyLimit 限制。文件上传仍需自行处理。
