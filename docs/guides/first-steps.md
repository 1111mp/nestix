# 第一步 · Hello World

先启动一个只返回问候语的接口。完成后，你会知道请求地址从哪里来，在哪里写处理方法，以及如何让应用找到它。[完整示例](../../examples/01-hello-world/README.md)

## 安装与创建项目

准备 Go 1.26.4+，将 Go 安装命令的目录（默认是 `$GOPATH/bin`）加入 PATH。在工作目录执行以下命令。

~~~sh
go install github.com/1111mp/nestix/cmd/nestix@v0.1.3-0.20261228025118-209d111e3e0c
nestix new hello-guide
cd hello-guide
~~~

打开刚生成的 `hello-guide`，先看两个文件。入口 `main.go` 决定端口和公共路径，根模块 `app.module.go` 决定应用里有哪些控制器。此时模块是空的，所以还没有可访问的业务接口。

接下来只改这个目录里的两个文件。新建 `controller.go` 定义接口，再替换 `app.module.go` 注册它。保留生成的 `main.go`、`go.mod`、`go.sum` 和 `nestix.yaml`。

## 新建 controller.go

在项目根目录创建这个文件。控制器声明 /hello，方法声明 GET /world。没有输入时用空结构体，成功时返回字符串和 nil。

~~~go
package main

import "context"

// @Controller /hello
type Controller struct{}

// @GET /world
func (*Controller) Hello(context.Context, struct{}) (string, error) { return "Hello, World!", nil }
~~~

### 为什么请求地址是 /api/hello/world

从左到右看，入口设置的 `/api` 对整个应用生效，`@Controller /hello` 对这个控制器的所有方法生效，`@GET /world` 只负责当前方法。要增加另一个问候接口，可以在同一个文件末尾再加一个方法，不需要注册第二个控制器。

注解写在对应声明正上方，保留双斜线。方法的第一个参数携带请求上下文，第二个参数接收输入。这里无需读取参数，所以用 `struct{}`。返回的字符串会编码成 JSON，因此稍后会看到双引号。

## 替换 app.module.go

将 Controller{} 加到 Controllers 中，应用启动时才会注册这个接口。

~~~go
package main

import "github.com/1111mp/nestix"

var AppModule = nestix.Module{
	Controllers: []any{Controller{}},
}
~~~

## 读懂入口

保留自动创建的 main.go。它以 AppModule 为根模块，为接口加上 /api 前缀，然后监听 8080。完整路径就是 /api/hello/world。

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

## 启动并请求

~~~sh
nestix dev
~~~

看到 Ready 后，另开终端执行以下命令。

~~~sh
curl -i http://127.0.0.1:8080/api/hello/world
# 200 "Hello, World!"
~~~

将问候语改为 Hello, Nestix! 并保存。dev 会自动热更新，再次请求就能看到新内容。如果返回 404，先检查 /api 前缀和 Controllers 注册。未运行 dev 时可以单独执行 `nestix generate`，它只生成代码，不启动服务。

## 自己加一个接口

把以下方法追加到 `controller.go` 末尾，保留原来的 Hello 方法。保存后等终端再次显示 Ready。

~~~go
// @GET /morning
func (*Controller) Morning(context.Context, struct{}) (string, error) {
    return "Good morning!", nil
}
~~~

~~~sh
curl -i http://127.0.0.1:8080/api/hello/morning
# 200 "Good morning!"
~~~

如果新接口返回 404，先看启动日志里是否出现 `GET /api/hello/morning`。没有这行时检查注解位置和终端里的编译错误。有这行时核对请求方法、端口和完整路径。

[指南目录](README.md) · 下一篇 [控制器](controllers.md)
