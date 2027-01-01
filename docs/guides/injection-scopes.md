# 依赖注入作用域

默认情况下，Fx 在每个应用启动时构造一次 Provider 和 Controller。数据库连接池、配置和并发安全的服务适合保持默认值。

## 请求级

在模块里标记需要隔离的依赖。显式标记的工厂可以把 context.Context 放在第一位。首次使用时传入当前请求链的上下文，可以从中读取执行信息。

```go
package tenant

import (
    "context"

    "github.com/1111mp/nestix"
    "github.com/1111mp/nestix/route"
)

type RequestInfo struct{ ID string }

func NewInfo(ctx context.Context) *RequestInfo {
    ex, _ := route.ExecutionFrom(ctx)
    return &RequestInfo{ID: ex.Request().Header.Get("X-Request-ID")}
}

type Service struct {
    Info *RequestInfo `inject:""`
}

// @Controller /tenant
type Controller struct {
    Service *Service `inject:""`
}

// @GET /request
func (c *Controller) Get(context.Context, struct{}) (string, error) {
    return c.Service.Info.ID, nil
}

var Module = nestix.Module{
    Providers: []any{nestix.RequestScoped(NewInfo), Service{}},
    Controllers: []any{Controller{}},
}
```

将 tenant.Module 放进根模块的 Imports，运行 `nestix dev`。请求 GET /tenant/request 会回显 X-Request-ID。该值来自客户端，不能用作身份凭证。

生成器按依赖顺序传播作用域。这里 Service 和 Controller 都会按请求创建。显式声明也可以写成 `nestix.RequestScoped(Controller{})`。同一请求中的 Guard、Interceptor、Pipe、Controller 和 Filter 共享同一注册的实例。全局组件可写成 `nestix.GlobalGuard(nestix.RequestScoped(AuthGuard{}))`。

构造是惰性的。先在 Guard 中使用的依赖看不到后续 Guard 才写入的值。Guard 返回的上下文应从传入的上下文派生。构造错误保留错误链并进入请求异常处理。请求结束时框架解除缓存引用，包括提前返回和 panic。资源关闭仍由业务管理。不要让后台任务持有请求对象。

## 按消费者创建瞬态实例

将 `nestix.Transient(NewLogger)` 放入 Providers。两个服务各有自己的 Logger。同一个服务通过两个参数注入同一注册时复用一个 Logger。单例服务保留自己的实例，只有消费者本身按请求创建时才在不同请求间获得新实例。若 Logger 又依赖 RequestInfo，整条依赖链会传播为请求级。

瞬态面向构造器注入。直接用于路由注解的组件请使用默认作用域或 RequestScoped。动态模块中请传入真实工厂，Value 包装的指针不会自动复制。生成的元数据需要共享的 Reflector。修改注册后重新生成，CLI 与运行库应使用匹配的版本。

## 实现与边界

编译期按消费者分配瞬态节点，跨模块可见性和循环依赖仍由现有模块图检查。单例交给 Fx，运行时按需调用请求级工厂，不创建 dig 子容器。只有依赖请求级 Controller 或组件的路由建立请求缓存；请求级全局组件会使所有已注册路由需要缓存，无关路由无需承担局部组件的缓存成本。这里的传播和按消费者隔离参考 NestJS v12.8.0 的 [InstanceWrapper](https://github.com/nestjs/nest/blob/4c54628262b57b439b64f93efa6941e6eef45e20/packages/core/injector/instance-wrapper.ts) 和 [Injector](https://github.com/nestjs/nest/blob/4c54628262b57b439b64f93efa6941e6eef45e20/packages/core/injector/injector.ts)。不提供跨请求复用的 durable scope 或 INQUIRER 令牌。

Scope 覆盖端点执行、异常 Filter 与响应编码/写出，端点返回后清理；外层 Gin middleware 的后置逻辑不再解析该 Scope。默认单例中的可变状态需要业务保证并发安全，请勿保存当前请求的用户或 DTO。框架维护所依赖的准确边界见[请求契约](../design/request-contract.md)。

## 独立示例 · [24-injection-scopes](../../examples/24-injection-scopes/README.md)

两个服务都注入同一个请求对象，各自获得独立的瞬态对象。控制器因依赖请求对象自动转为请求级。将编号改为 B 再请求，结果应为 B。若两种实例关系有误，示例返回 500。

在仓库根目录执行 `cd examples/24-injection-scopes && nestix dev` 可直接预览。要自己修改代码，在工作目录中执行以下命令，将下方完整代码保存为项目的 main.go，替换默认入口。

```sh
go install github.com/1111mp/nestix/cmd/nestix@v0.3.0
nestix new demo24
cd demo24
```

```go
package main

import (
	"context"
	"log"

	"github.com/1111mp/nestix"
	"github.com/1111mp/nestix/route"
)

type Info struct{ ID string }

func NewInfo(ctx context.Context) *Info {
	ex, _ := route.ExecutionFrom(ctx)
	return &Info{ID: ex.Request().Header.Get("X-ID")}
}

type Counter struct{ Count int }
type Left struct {
	Info    *Info    `inject:""`
	Counter *Counter `inject:""`
}
type Right struct {
	Info    *Info    `inject:""`
	Counter *Counter `inject:""`
}

// @Controller /demo
type Controller struct {
	Left  *Left  `inject:""`
	Right *Right `inject:""`
}

// @GET /check
func (c *Controller) Check(context.Context, struct{}) (string, error) {
	if c.Left.Info != c.Right.Info || c.Left.Counter == c.Right.Counter {
		return "", &route.Error{Status: 500, Code: "WRONG_SCOPE"}
	}
	return c.Left.Info.ID, nil
}

var DemoModule = nestix.Module{Providers: []any{nestix.RequestScoped(NewInfo), nestix.Transient(Counter{}), Left{}, Right{}}, Controllers: []any{Controller{}}}

func main() {
	if err := nestix.New(DemoModule).Listen(":8080"); err != nil {
		log.Fatal(err)
	}
}
```

运行 `nestix dev`，另开终端验证。

```sh
curl -i -H "X-ID: A" http://localhost:8080/demo/check
```

预期状态码为 200，JSON 正文为 `"A"`。运行中的 `nestix dev` 会在保存后自动重新生成并热更新。未启动开发服务时，可单独执行 `nestix generate`。
