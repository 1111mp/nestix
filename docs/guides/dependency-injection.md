# 依赖注入

用构造函数初始化服务。本章使用[示例 04](../../examples/04-dependency-injection/README.md)。下面的文件都已包含在项目中。

## 1. 用函数创建一个可用的服务

当零值无法工作时，写一个构造函数。NewSettings 提供配置，NewService 用配置初始化私有字段。构造失败时返回错误，避免调用方拿到半初始化的服务。

[service.go](../../examples/04-dependency-injection/service.go)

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

[app.module.go](../../examples/04-dependency-injection/app.module.go)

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

[controller.go](../../examples/04-dependency-injection/controller.go)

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

## 运行并验证

按[示例说明](../../examples/README.md)准备环境，在仓库根目录启动，看到 Ready 后另开终端发请求。

~~~sh
python3 examples/run.py 04-dependency-injection
~~~

~~~sh
curl -i http://127.0.0.1:8080/api/hello/Ada
# 200 "Welcome, Ada!"
~~~

## 动手改一次

把 Prefix 的默认值改为 Hi, 加一个空格。重新请求应得到 "Hi, Ada!"。如果没有变化，检查 NESTIX_EXAMPLE_PREFIX 是否覆盖了默认值。

修改终端显示的临时副本，dev 会在保存后自动热更新。退出后副本会删除。未运行 dev 时，在[持久副本](../../examples/README.md#本地预览--local-preview)中可单独运行 `nestix generate`。

---

[指南目录](README.md) · 上一篇 [拦截器](interceptors.md) · 下一篇 [跨模块注入](components.md)
