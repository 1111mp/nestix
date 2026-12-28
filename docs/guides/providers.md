# 服务与 Provider

把问候逻辑移出控制器，注入可复用的服务。本章使用[示例 03](../../examples/03-provider/README.md)。下面的文件都已包含在项目中。

## 1. 定义服务

Provider 是模块能提供给其他组件使用的依赖。这里的 Service 只处理字符串，不读取 HTTP 请求。可以直接调用 Greet 测试它。

[service.go](../../examples/03-provider/service.go)

~~~go
package main

type Service struct{}

func (*Service) Greet(name string) string { return "Hello, " + name + "!" }
~~~

## 2. 让模块提供服务

Service 不需要初始参数，直接把 Service{} 放进 Providers。Controllers 列出使用它的控制器。

[app.module.go](../../examples/03-provider/app.module.go)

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

[controller.go](../../examples/03-provider/controller.go)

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
python3 examples/run.py 03-provider
~~~

~~~sh
curl -i http://127.0.0.1:8080/api/hello/Ada
# 200 "Hello, Ada!"
~~~

## 动手改一次

在 Greet 中将 Hello 改为 Hi，重新请求应得到 "Hi, Ada!"。如果服务无法注入，检查模块的 Providers 和字段标签。

修改终端显示的临时副本，dev 会在保存后自动热更新。退出后副本会删除。未运行 dev 时，在[持久副本](../../examples/README.md#本地预览--local-preview)中可单独运行 `nestix generate`。

---

[指南目录](README.md) · 上一篇 [控制器](controllers.md) · 下一篇 [模块](modules.md)
