# 控制器、Provider 与模块

## 让问候模块使用称谓模块

希望问候语变成 `Hello, Dr. Ada!`，同时允许别的模块复用称谓规则。让 names 定义一个只含 `Format` 的接口并导出它。greetings 只依赖这个接口，以后称谓来自数据库还是固定文本，都不会改变控制器的调用方式。

[完整项目](../../examples/06-multi-module/README.md) · [接入已有项目](#接入已有项目)

## 创建练习项目

准备 Go 1.26.4 或更高版本，确保 Go 安装的命令在 PATH 中。以下命令在存放项目的目录执行。每章使用独立目录，已安装相同版本的 CLI 可跳过第一行。

~~~sh
go install github.com/1111mp/nestix/cmd/nestix@v0.1.3-0.20261228025118-209d111e3e0c
nestix new lesson06
cd lesson06
~~~

下面的路径相对于这个新目录。已有文件用整段代码替换，新文件按标题创建。保留脚手架生成的 go.mod、go.sum 和 nestix.yaml。

## 让两个包协作

先创建 `internal/names` 和 `internal/greetings` 两个目录。

### 新建 `internal/names/module.go`

Service 实现 Formatter。Exports 公开的是接口，使用方无需知道具体实现。

~~~go
package names

import "github.com/1111mp/nestix"

// @Discover
var Module = nestix.Module{Exports: []any{nestix.Export[Formatter]()}}

type Formatter interface{ Format(string) string }

// @Provider
type Service struct{}

func (*Service) Format(name string) string { return "Dr. " + name }
~~~

### 新建 `internal/greetings/module.go`

在消费服务的模块中直接导入 names.Module。

~~~go
package greetings

import (
	"lesson06/internal/names"
	"github.com/1111mp/nestix"
)

// @Discover
var Module = nestix.Module{Imports: []nestix.Module{names.Module}}
~~~

### 新建 `internal/greetings/controller.go`

注入字段的类型与导出接口一致。调用 Format 后，Ada 变成 Dr. Ada。

~~~go
package greetings

import (
	"context"
	"lesson06/internal/names"
)

// @Controller /hello
type Controller struct {
	Names names.Formatter `inject:""`
}
type input struct {
	Name string `uri:"name" binding:"required"`
}

// @GET /:name
func (c *Controller) Hello(_ context.Context, in input) (string, error) {
	return "Hello, " + c.Names.Format(in.Name) + "!", nil
}
~~~

### 替换 `app.module.go`

根模块只需要导入 greetings，后者会带上自己的依赖。

~~~go
package main

import (
	"lesson06/internal/greetings"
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
# 200 "Hello, Dr. Ada!"
~~~

## 动手改一次

把 names 包里的 Dr. 改成 Prof.，保存后重试，结果应为 "Hello, Prof. Ada!"。

运行中的 `nestix dev` 会在保存源码后自动热更新。未运行 dev 时，可在项目根目录单独执行 `nestix generate` 检查生成结果，它不会启动 HTTP 服务。

## 接入已有项目

在已有项目中把导入路径的 `lesson06` 换成 go.mod 中的模块名。提供方导出 `Formatter`，使用方直接导入 `names.Module`。仅在根模块并列导入两者，greetings 仍然看不到 names 的服务。

---

[指南目录](README.md) · 上一篇 [依赖注入](dependency-injection.md) · 下一篇 [Provider 初始化错误](provider-errors.md)
