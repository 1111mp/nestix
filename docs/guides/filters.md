# HTTP 异常过滤器

订单重复和订单锁定都适合返回 409，客户端却需要不同的错误码。这里用路径参数模拟失败原因，让同一个控制器逐层选择处理者。[完整项目](../../examples/18-filters/README.md)

## 创建订单接口

使用支持异常过滤器的配套 CLI 和框架。跟随仓库源码时，也可在仓库根目录执行 `python3 examples/run.py 18-filters`，直接跳到验证请求。

~~~sh
go install github.com/1111mp/nestix/cmd/nestix@v0.1.3-0.20261228074305-83d441c86a7f
nestix new lesson18
cd lesson18
~~~

将 `app.module.go` 完整替换为以下内容。方法优先处理重复订单，控制器接手锁定错误，其余冲突交给模块提供的全局过滤器。用 %w 包装后仍能按类型匹配。

~~~go
package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/1111mp/nestix"
	"github.com/1111mp/nestix/route"
)

type Conflict struct{ Kind string }

func (*Conflict) Error() string { return "private order details" }

type Policy struct{ Status int }

func NewPolicy() *Policy { return &Policy{Status: 409} }

type MethodFilter struct {
	Policy *Policy `inject:""`
}

func (f *MethodFilter) Catch(_ context.Context, err error) (*route.Error, bool) {
	if e, ok := errors.AsType[*Conflict](err); ok && e.Kind == "duplicate" {
		return &route.Error{Status: f.Policy.Status, Code: "DUPLICATE"}, true
	}
	return nil, false
}

type OrderFilter struct{}

func (*OrderFilter) Catch(_ context.Context, err error) (*route.Error, bool) {
	if e, ok := errors.AsType[*Conflict](err); ok && (e.Kind == "duplicate" || e.Kind == "locked") {
		return &route.Error{Status: 409, Code: "ORDER_LOCKED"}, true
	}
	return nil, false
}

func NewGlobalFilter(p *Policy) route.ExceptionFilter {
	return route.Catch[*Conflict](func(context.Context, *Conflict) *route.Error {
		return &route.Error{Status: p.Status, Code: "CONFLICT"}
	})
}

// @Controller /orders
// @UseFilters OrderFilter
type Orders struct{}
type Input struct {
	Kind string `uri:"kind"`
}

// @GET /:kind
// @UseFilters MethodFilter
func (*Orders) Get(_ context.Context, in Input) (string, error) {
	switch in.Kind {
	case "ok":
		return "ok", nil
	case "unknown":
		return "", errors.New("private storage details")
	case "panic":
		panic("private panic")
	}
	return "", fmt.Errorf("save: %w", &Conflict{Kind: in.Kind})
}

var AppModule = nestix.Module{
	Controllers: []any{Orders{}},
	Providers:   []any{NewPolicy, nestix.GlobalFilter(NewGlobalFilter)},
}
~~~

### 局部过滤器需要注册吗？

这里的 MethodFilter 和 OrderFilter 都不用写入 Providers。同包公开具体结构体可由宿主模块自动构造，同一模块复用。已有唯一可见注册时优先复用它。跨包类型要显式提供并导出，需要自定义工厂时也要注册工厂。

字段依赖仍须由本模块、直接导入模块的导出或全局导出提供。删除 NewPolicy 后生成会失败。模块内的 GlobalFilter 由声明模块解析依赖，相当于 NestJS 的 APP_FILTER。单独设置 Global 只共享导出。

## 在入口添加全局实例

将 `main.go` 替换为以下内容。UseGlobalFilters 接收自己构造的实例，依赖也由调用者提供。请勿在共享实例上存放请求状态。

~~~go
package main

import (
	"context"
	"log"

	"github.com/1111mp/nestix"
	"github.com/1111mp/nestix/route"
)

func main() {
	app := nestix.New(AppModule)
	app.UseGlobalFilters(route.Catch[route.PanicError](func(context.Context, route.PanicError) *route.Error {
		return &route.Error{Status: 500, Code: "REQUEST_FAILED"}
	}))
	if err := app.Listen(":8080"); err != nil {
		log.Fatal(err)
	}
}
~~~

## 验证请求

运行 `nestix dev`，保存修改会自动热更新。未运行 dev 时可单独执行 `nestix generate` 检查生成结果。服务启动后在另一个终端执行以下命令。

~~~sh
for kind in ok duplicate locked other unknown panic; do
  curl -sS -w ' HTTP %{http_code}\n' "http://localhost:8080/orders/$kind"
done
~~~

~~~text
"ok" HTTP 200
{"code":"DUPLICATE"} HTTP 409
{"code":"ORDER_LOCKED"} HTTP 409
{"code":"CONFLICT"} HTTP 409
{"code":"INTERNAL"} HTTP 500
{"code":"REQUEST_FAILED"} HTTP 500
~~~

## 谁先处理？

按方法、控制器、应用实例、模块全局依次尝试。每组从后往前，返回 false 才继续，首个 true 独占处理。把方法注解改为 `@UseFilters OrderFilter, MethodFilter`，duplicate 仍返回 DUPLICATE。交换为 `@UseFilters MethodFilter, OrderFilter` 后得到 ORDER_LOCKED。这里故意让两个条件重叠以观察顺序。使用 `route.Catch[error]` 兜底时应在同组最先声明。

普通错误无人匹配时继续走 [SetErrorMapper](errors.md) 和默认响应。Guard 拒绝、绑定校验失败、拦截器和控制器返回的错误均可处理。拦截器已经消化的错误不会再次分派。

## 安全边界

只返回 400–599 和非空公开码，不要回传 err.Error()。框架统一写响应，已写入的内容不再覆盖。命中后返回 nil、非法响应或过滤器自身 panic 均直接返回 500 INTERNAL。端点 panic 只提供 PanicError，未匹配时直接返回 500 INTERNAL。

与 [NestJS](https://docs.nestjs.com/exception-filters) 的异常类匹配不同，Go 使用错误链和类型匹配。这里保留 Gin 的未知路径 404。路由前中间件自行响应或 panic、序列化失败和启动错误均在过滤器范围之外。
