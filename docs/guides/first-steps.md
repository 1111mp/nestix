# 第一步 · Hello World

先启动一个只返回问候语的接口。完成后，你会知道请求地址从哪里来，在哪里写处理方法，以及如何让应用找到它。[完整示例](../../examples/01-hello-world/README.md)

## 安装与创建项目

准备 Go 1.26.4+，将 Go 安装命令的目录（默认是 `$GOPATH/bin`）加入 PATH。在工作目录执行以下命令。

~~~sh
go install github.com/1111mp/nestix/cmd/nestix@v0.1.2
nestix new hello-guide
cd hello-guide
~~~

新项目已经有 main.go 和 app.module.go。此时还没有接口，先完成下面两步。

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

[指南目录](README.md) · 下一篇 [控制器](controllers.md)
