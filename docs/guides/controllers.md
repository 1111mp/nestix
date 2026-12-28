# 控制器

## 让 URL 决定问候谁

先看请求 `GET /api/hello/Ada`。其中 `/api` 是应用前缀，`/hello` 是一组接口共用的路径，最后的 `Ada` 每次都可以不同。让控制器只声明后两部分，这样以后统一改前缀时，所有方法都不用动。

[完整项目](../../examples/02-controller/README.md) · [接入已有项目](#接入已有项目)

## 创建练习项目

准备 Go 1.26.4 或更高版本，确保 Go 安装的命令在 PATH 中。以下命令在存放项目的目录执行。每章使用独立目录，已安装相同版本的 CLI 可跳过第一行。

~~~sh
go install github.com/1111mp/nestix/cmd/nestix@v0.1.3-0.20261228025118-209d111e3e0c
nestix new lesson02
cd lesson02
~~~

下面的路径相对于这个新目录。已有文件用整段代码替换，新文件按标题创建。保留脚手架生成的 go.mod、go.sum 和 nestix.yaml。

## 1. 声明接口

控制器把一组相关的请求放在一起。@Controller /hello 是公共路径，@GET /:name 声明方法和剩余路径。冒号表示这里接收一个值。请求 /api/hello/Ada 时，uri 标签把 Ada 填入 Name。字段必须导出，标签中的名字必须和路径一致。

### 新建 `controller.go`

~~~go
package main

import "context"

// @Controller /hello
type Controller struct{}
type input struct {
	Name string `uri:"name" binding:"required"`
}

// @GET /:name
func (c *Controller) Hello(_ context.Context, in input) (string, error) {
	return "Hello, " + in.Name + "!", nil
}
~~~

## 2. 注册控制器

将 Controller{} 加入根模块的 Controllers。如果缺少这一步，即使方法上写了注解也不会注册接口。

### 替换 `app.module.go`

~~~go
package main

import "github.com/1111mp/nestix"

var AppModule = nestix.Module{
	Controllers: []any{Controller{}},
}
~~~

## 3. 设置公共前缀

SetGlobalPrefix 让所有接口共用 /api。不要在控制器路径里重复添加它。Listen 启动服务，方法返回的字符串会被编码成 JSON。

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

把 @GET /:name 改为 @GET /guest/:name。旧地址返回 404，新地址 /api/hello/guest/Ada 返回问候语。

运行中的 `nestix dev` 会在保存源码后自动热更新。未运行 dev 时，可在项目根目录单独执行 `nestix generate` 检查生成结果，它不会启动 HTTP 服务。

## 接入已有项目

在自己的控制器里增加方法，保留原来的接收者类型。把动态段写成 `:name`，把接收它的字段写成大写开头的 `Name`，两处通过 `uri:"name"` 关联。已有控制器只需注册一次。

---

[指南目录](README.md) · 上一篇 [第一步](first-steps.md) · 下一篇 [服务与 Provider](providers.md)
