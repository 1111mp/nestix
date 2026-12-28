# 依赖注入

## 把可配置的问候语交给服务

空结构体适合无状态服务。如果服务在第一次调用之前必须拿到配置，就用构造函数说明它需要什么。这里控制器只要一个 `*Service`。Nestix 先调用 `NewSettings` 读取前缀，再把返回值传给 `NewService`，最终填好控制器字段。

[完整项目](../../examples/04-dependency-injection/README.md) · [接入已有项目](#接入已有项目)

## 创建练习项目

准备 Go 1.26.4 或更高版本，确保 Go 安装的命令在 PATH 中。以下命令在存放项目的目录执行。每章使用独立目录，已安装相同版本的 CLI 可跳过第一行。

~~~sh
go install github.com/1111mp/nestix/cmd/nestix@v0.1.3-0.20261228025118-209d111e3e0c
nestix new lesson04
cd lesson04
~~~

下面的路径相对于这个新目录。已有文件用整段代码替换，新文件按标题创建。保留脚手架生成的 go.mod、go.sum 和 nestix.yaml。

## 1. 用函数创建一个可用的服务

当零值无法工作时，写一个构造函数。NewSettings 提供配置，NewService 用配置初始化私有字段。构造失败时返回错误，避免调用方拿到半初始化的服务。

### 新建 `service.go`

~~~go
package main

import (
	"errors"
	"strings"

	"github.com/1111mp/nestix/appconfig"
)

type Settings struct {
	Prefix string `env:"NESTIX_EXAMPLE_PREFIX" default:"Welcome, " validate:"required"`
}

func NewSettings(lookup appconfig.Lookup) (*Settings, error) { return appconfig.Load[Settings](lookup) }

type Service struct{ prefix string }

func NewService(cfg *Settings) (*Service, error) {
	if strings.TrimSpace(cfg.Prefix) == "" {
		return nil, errors.New("greeting prefix is required")
	}
	return &Service{prefix: cfg.Prefix}, nil
}

func (s *Service) Greet(name string) string { return s.prefix + name + "!" }
~~~

## 2. 注册构造函数

把函数本身放入 Providers，不加调用括号。Nestix 根据参数类型传入依赖。不要再为同一个类型注册 Service{}。

### 替换 `app.module.go`

~~~go
package main

import "github.com/1111mp/nestix"

var AppModule = nestix.Module{
	Providers:   []any{NewSettings, NewService},
	Controllers: []any{Controller{}},
}
~~~

## 3. 使用构造结果

注入字段写返回值类型 *Service，不写构造函数类型。这样修改服务初始化方式时，控制器仍然只负责调用 Greet。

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
# 200 "Welcome, Ada!"
~~~

## 动手改一次

把 Prefix 的默认值改为 Hi, 加一个空格。重新请求应得到 "Hi, Ada!"。如果没有变化，检查 NESTIX_EXAMPLE_PREFIX 是否覆盖了默认值。

运行中的 `nestix dev` 会在保存源码后自动热更新。未运行 dev 时，可在项目根目录单独执行 `nestix generate` 检查生成结果，它不会启动 HTTP 服务。

## 接入已有项目

在原模块中注册 `NewSettings` 和 `NewService` 两个函数，保留函数名，不加括号。若已有 `Service{}`，用构造函数替换这项，避免同一个类型有两个来源。服务的私有字段由构造函数赋值，控制器只声明对服务的依赖。

---

[指南目录](README.md) · 上一篇 [拦截器](interceptors.md) · 下一篇 [跨模块注入](components.md)
