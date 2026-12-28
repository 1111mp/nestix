# 依赖注入

让 Service 负责问候，让 Formatter 负责排版。控制器只调用 Service，无需知道排版规则。依赖注入就是让使用方声明需要谁，由 Nestix 创建并填好这些字段。

[完整示例](../../examples/04-dependency-injection/README.md) · [接入已有项目](#接入已有项目)

## 创建练习项目

准备 Go 1.26.4 或更高版本，确保 Go 安装的命令在 PATH 中。以下命令在存放项目的目录执行。每章使用独立目录，已安装相同版本的 CLI 可跳过第一行。

~~~sh
go install github.com/1111mp/nestix/cmd/nestix@v0.1.3-0.20261228025118-209d111e3e0c
nestix new lesson04
cd lesson04
~~~

下面的路径相对于这个新目录。已有文件用整段代码替换，新文件按标题创建。保留脚手架生成的 go.mod、go.sum 和 nestix.yaml。

## 1. 给服务注入另一个服务

先看 Greet 方法。它直接使用 s.Formatter。字段必须导出，类型写成指针，inject 空标签告诉 Nestix 按类型寻找提供者。

### 新建 `service.go`

~~~go
package main

type Formatter struct{}

func (*Formatter) Welcome(name string) string { return "Welcome, " + name + "!" }

type Service struct {
	Formatter *Formatter `inject:""`
}

func (s *Service) Greet(name string) string { return s.Formatter.Welcome(name) }
~~~

## 2. 让控制器只依赖 Service

访问 /hello/Ada 时，控制器取出路径中的 Ada，再把它交给 Greet。即使以后增加新的排版规则，控制器也不用改。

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

## 3. 登记两个服务

将 Formatter 和 Service 都放进 Providers。字段标签说明谁需要它，模块登记说明从哪里获得它。Controller 单独放进 Controllers。

### 替换 `app.module.go`

~~~go
package main

import "github.com/1111mp/nestix"

var AppModule = nestix.Module{
	Providers:   []any{Formatter{}, Service{}},
	Controllers: []any{Controller{}},
}
~~~

## 4. 启动应用

全局前缀 /api 会加到每条路由前面。已有入口可以保留，下面给出练习项目的完整入口。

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

在项目根目录运行。保存 Go 源码后 dev 会自动热更新。未运行 dev 时，可以单独执行 `nestix generate`，它只生成代码，不启动服务。

~~~sh
nestix dev
~~~

看到 Ready 后，在另一个终端执行请求。

~~~sh
curl -i http://127.0.0.1:8080/api/hello/Ada
# 200 "Welcome, Ada!"
~~~

把 Formatter.Welcome 中的 Welcome 改为 Hi，保存后再请求，预期得到 "Hi, Ada!"。如果生成时报缺少依赖，检查 Providers 是否遗漏 Formatter{}。

## 接入已有项目

复制 service.go 到业务包并调整 package。把 Formatter{}、Service{} 追加到该模块的 Providers，在原控制器中加入上面带标签的 Service 字段，调用 c.Service.Greet(name)。已有同类型注册时只保留一份。手写单测时直接用 `&Service{Formatter: &Formatter{}}` 创建服务。

---

[指南目录](README.md) · 上一篇 [拦截器](interceptors.md) · 下一篇 [跨模块注入](components.md)
