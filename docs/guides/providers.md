# 服务与 Provider

## 把问候规则从控制器移到服务

如果网页和移动端都要生成问候语，把拼接规则写在两个控制器里，改一次标点也要改两处。这里把规则放进一个普通 Go 类型 `Service`，让控制器只负责接收姓名和返回结果。把这个类型登记到模块之后，Nestix 就能把它提供给需要它的控制器，这就是 Provider。

[完整项目](../../examples/03-provider/README.md) · [接入已有项目](#接入已有项目)

## 创建练习项目

准备 Go 1.26.4 或更高版本，确保 Go 安装的命令在 PATH 中。以下命令在存放项目的目录执行。每章使用独立目录，已安装相同版本的 CLI 可跳过第一行。

~~~sh
go install github.com/1111mp/nestix/cmd/nestix@v0.1.3-0.20261228025118-209d111e3e0c
nestix new lesson03
cd lesson03
~~~

下面的路径相对于这个新目录。已有文件用整段代码替换，新文件按标题创建。保留脚手架生成的 go.mod、go.sum 和 nestix.yaml。

## 1. 定义服务

Provider 是模块能提供给其他组件使用的依赖。这里的 Service 只处理字符串，不读取 HTTP 请求。可以直接调用 Greet 测试它。

### 新建 `service.go`

~~~go
package main

type Service struct{}

func (*Service) Greet(name string) string { return "Hello, " + name + "!" }
~~~

## 2. 让模块提供服务

Service 不需要初始参数，直接把 Service{} 放进 Providers。Controllers 列出使用它的控制器。

### 替换 `app.module.go`

~~~go
package main

import "github.com/1111mp/nestix"

var AppModule = nestix.Module{
	Providers:   []any{Service{}},
	Controllers: []any{Controller{}},
}
~~~

## 3. 在控制器里使用

声明导出的 *Service 字段，添加 inject 空标签。框架提供实例，方法只需调用 c.Service.Greet。测试时也可以手动传入 Service。

### 新建 `controller.go`

~~~go
package main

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

在 Greet 中将 Hello 改为 Hi，重新请求应得到 "Hi, Ada!"。如果服务无法注入，检查模块的 Providers 和字段标签。

运行中的 `nestix dev` 会在保存源码后自动热更新。未运行 dev 时，可在项目根目录单独执行 `nestix generate` 检查生成结果，它不会启动 HTTP 服务。

## 接入已有项目

复制服务文件到控制器所在包，在原模块的 `Providers` 追加 `Service{}`，再把带 `inject` 标签的字段加到原控制器里。不要在每个请求里重新创建服务。直接调用 `(&Service{}).Greet("Ada")` 就能单测规则，无需启动 HTTP。

---

[指南目录](README.md) · 上一篇 [控制器](controllers.md) · 下一篇 [模块](modules.md)
