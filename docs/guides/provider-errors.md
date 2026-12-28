# Provider 初始化错误

## 在接收请求之前发现错误配置

如果只想读取环境变量，请先看[应用配置](app-config.md)。这里用语言选择模拟一个可能失败的初始化操作。服务只支持英语和法语。如果部署时写成 es，等第一个用户发请求才报错就太晚了。让构造函数返回第二个结果 error。只有拿到了可用的服务，应用才应该开始监听端口。

[完整项目](../../examples/15-provider-errors/README.md) · [接入已有项目](#接入已有项目)

## 创建练习项目

准备 Go 1.26.4 或更高版本，确保 Go 安装的命令在 PATH 中。以下命令在存放项目的目录执行。每章使用独立目录，已安装相同版本的 CLI 可跳过第一行。

~~~sh
go install github.com/1111mp/nestix/cmd/nestix@v0.1.3-0.20261228025118-209d111e3e0c
nestix new lesson15
cd lesson15
~~~

下面的路径相对于这个新目录。已有文件用整段代码替换，新文件按标题创建。保留脚手架生成的 go.mod、go.sum 和 nestix.yaml。

## 给构造函数增加错误返回值

### 新建 `greeting.go`

先处理未配置和支持的语言。其他值返回 nil 和一条能指导修复的错误。不要在构造函数里调用 log.Fatal，这样测试可以直接调用它并检查错误，进程退出留给入口处理。

~~~go
package main

import (
	"errors"
	"os"
)

type Greeting struct{ Prefix string }

func NewGreeting() (*Greeting, error) {
	lang := os.Getenv("HELLO_LANGUAGE")
	switch lang {
	case "", "en":
		return &Greeting{Prefix: "Hello"}, nil
	case "fr":
		return &Greeting{Prefix: "Bonjour"}, nil
	default:
		return nil, errors.New("HELLO_LANGUAGE must be en or fr")
	}
}
~~~

## 定义接收请求的方法

### 新建 `controller.go`

控制器只接收已经初始化好的 Greeting。把语言选择留在构造函数里，方法内就不需要为不支持的语言设计 HTTP 响应。

~~~go
package main

import (
	"context"
)

// @Controller /hello
type Controller struct {
	Greeting *Greeting `inject:""`
}
type Input struct {
	Name string `uri:"name" binding:"required"`
}

// @GET /:name
func (c *Controller) Hello(_ context.Context, in Input) (string, error) {
	return c.Greeting.Prefix + ", " + in.Name + "!", nil
}
~~~

## 把功能接到应用里

模块登记 NewGreeting 这个函数。控制器依赖它的结果，启动时会触发构造。入口检查 Listen 返回的错误，所以即使端口没有开启，你仍能在终端看到诊断。

### 替换 `app.module.go`

~~~go
package main

import (
	"github.com/1111mp/nestix"
)

var AppModule = nestix.Module{
	Providers:   []any{NewGreeting},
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
curl -i http://127.0.0.1:8080/api/hello/Ada
# 200 "Hello, Ada!"
~~~

## 动手改一次

停止后用 HELLO_LANGUAGE=es 启动。查看错误末尾的 `HELLO_LANGUAGE must be en or fr`，这就是 NewGreeting 返回的原因。此时端口没有监听。换成 fr 再启动，预期 "Bonjour, Ada!"。若仍收到旧响应，检查是否有另一个进程占用 8080。

每次先按 Ctrl+C 停止前一个进程。第一条演示启动失败，第二条用于恢复后重试上面的请求。

~~~sh
HELLO_LANGUAGE=es nestix dev
HELLO_LANGUAGE=fr nestix dev
~~~

运行中的 `nestix dev` 会在保存源码后自动热更新。未运行 dev 时，可在项目根目录单独执行 `nestix generate` 检查生成结果，它不会启动 HTTP 服务。

## 接入已有项目

复制 `greeting.go` 到业务模块，在 `Providers` 注册 `NewGreeting`，再把 `Greeting *Greeting` 字段和注入标签加到使用方。移除同类型的自动构造注册。将语言判断替换为自己的初始化操作，失败时返回具体原因，避免把密码或连接串写进错误。

## 何时返回错误

可预先检查的依赖缺失或配置不支持时，在构造阶段返回错误。单次查询找不到记录时，让方法返回业务错误，参见[错误映射](errors.md)。不要把凭据放进诊断信息。

---

[指南目录](README.md) · 上一篇 [跨模块注入](components.md) · 下一篇 [请求生命周期](request-lifecycle.md)
