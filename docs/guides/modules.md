# 模块

将控制器和服务组织成可导入的业务模块。本章使用[示例 05](../../examples/05-module/README.md)。下面的文件都已包含在项目中。

## 1. 标记服务

在 internal/greetings 里创建服务。@Provider 把它标为当前包可发现的依赖。

[internal/greetings/service.go](../../examples/05-module/internal/greetings/service.go)

~~~go
package greetings

// @Provider
type Service struct{}

func (*Service) Greet(name string) string { return "Hello, " + name + "!" }
~~~

## 2. 添加同一业务的入口

将控制器放在同一个包中，使用 inject 引用服务。模块的名字不会自动进入 URL。

[internal/greetings/controller.go](../../examples/05-module/internal/greetings/controller.go)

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

[internal/greetings/module.go](../../examples/05-module/internal/greetings/module.go)

~~~go
package greetings

import "github.com/1111mp/nestix"

// @Discover
var Module = nestix.Module{}
~~~

## 4. 从根模块导入

把 greetings.Module 加入 Imports。Go 的 import 只让代码能引用包，模块的 Imports 才把它接入应用。复制到自己的项目时，请按 go.mod 修改导入路径。

[app.module.go](../../examples/05-module/app.module.go)

~~~go
package main

import (
	"example.com/05-module/internal/greetings"
	"github.com/1111mp/nestix"
)

var AppModule = nestix.Module{Imports: []nestix.Module{greetings.Module}}
~~~

## 运行并验证

按[示例说明](../../examples/README.md)准备环境，在仓库根目录启动，看到 Ready 后另开终端发请求。

~~~sh
python3 examples/run.py 05-module
~~~

~~~sh
curl -i http://127.0.0.1:8080/api/hello/Ada
# 200 "Hello, Ada!"
~~~

## 动手改一次

把服务里的 Hello 改为 Hi，观察响应随之变化。如果接口不存在，检查根模块是否导入 greetings.Module，以及 @Discover 是否和控制器在同一个包里。

修改终端显示的临时副本，dev 会在保存后自动热更新。退出后副本会删除。未运行 dev 时，在[持久副本](../../examples/README.md#本地预览--local-preview)中可单独运行 `nestix generate`。

---

[指南目录](README.md) · 上一篇 [服务与 Provider](providers.md) · 下一篇 [中间件](middleware.md)
