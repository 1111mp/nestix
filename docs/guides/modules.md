# 模块

## 把问候接口搬进独立的包

当根目录同时出现用户、订单和问候服务时，先按业务拆包。这个练习把问候相关的代码放在 `internal/greetings`，根目录只负责启动和导入模块。移动文件不会改变调用方访问的 URL。

[完整项目](../../examples/05-module/README.md) · [接入已有项目](#接入已有项目)

## 创建练习项目

准备 Go 1.26.4 或更高版本，确保 Go 安装的命令在 PATH 中。以下命令在存放项目的目录执行。每章使用独立目录，已安装相同版本的 CLI 可跳过第一行。

~~~sh
go install github.com/1111mp/nestix/cmd/nestix@v0.1.3-0.20261228025118-209d111e3e0c
nestix new lesson05
cd lesson05
~~~

下面的路径相对于这个新目录。已有文件用整段代码替换，新文件按标题创建。保留脚手架生成的 go.mod、go.sum 和 nestix.yaml。

先创建 `internal/greetings` 目录。

## 1. 标记服务

在 internal/greetings 里创建服务。@Provider 把它标为当前包可发现的依赖。

### 新建 `internal/greetings/service.go`

~~~go
package greetings

// @Provider
type Service struct{}

func (*Service) Greet(name string) string { return "Hello, " + name + "!" }
~~~

## 2. 添加同一业务的入口

将控制器放在同一个包中，使用 inject 引用服务。模块的名字不会自动进入 URL。

### 新建 `internal/greetings/controller.go`

~~~go
package greetings

import "context"

// @Controller /hello
type Controller struct {
	Service *Service `inject:""`
}
type input struct {
	Name string `uri:"name" binding:"required"`
}

// @GET /:name
func (c *Controller) Hello(_ context.Context, in input) (string, error) {
	return c.Service.Greet(in.Name), nil
}
~~~

## 3. 声明业务模块

@Discover 让模块收集当前包声明的组件。它不会自动导入其他业务模块。

### 新建 `internal/greetings/module.go`

~~~go
package greetings

import "github.com/1111mp/nestix"

// @Discover
var Module = nestix.Module{}
~~~

## 4. 从根模块导入

把 greetings.Module 加入 Imports。Go 的 import 只让代码能引用包，模块的 Imports 才把它接入应用。复制到自己的项目时，请按 go.mod 修改导入路径。

### 替换 `app.module.go`

~~~go
package main

import (
	"lesson05/internal/greetings"
	"github.com/1111mp/nestix"
)

var AppModule = nestix.Module{Imports: []nestix.Module{greetings.Module}}
~~~

## 启动入口

### 替换 `main.go`

保留 /api 前缀并监听 8080 端口。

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

把服务里的 Hello 改为 Hi，观察响应随之变化。如果接口不存在，检查根模块是否导入 greetings.Module，以及 @Discover 是否和控制器在同一个包里。

运行中的 `nestix dev` 会在保存源码后自动热更新。未运行 dev 时，可在项目根目录单独执行 `nestix generate` 检查生成结果，它不会启动 HTTP 服务。

## 接入已有项目

在已有项目中，把上面导入路径开头的 `lesson05` 换成 go.mod 第一行的模块名。将 `greetings.Module` 追加到根模块的 `Imports`。如果从旧控制器迁移，移除旧注册，避免同一个方法和路径被注册两次。

---

[指南目录](README.md) · 上一篇 [服务与 Provider](providers.md) · 下一篇 [中间件](middleware.md)
