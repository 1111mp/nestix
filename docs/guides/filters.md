# HTTP 异常过滤器

订单重复时，客户端需要知道能否重试，却不应该看到数据库错误。异常过滤器（Filter）把请求中未处理的错误转换成 HTTP 状态码和公开错误码。控制器只需返回错误。

只想统一普通错误的默认格式？先看[错误映射](errors.md)。如果某个接口或某类错误需要单独处理，就用 Filter。

## 实现第一个 Filter

先让一个接口把重复订单转换成 HTTP 409。已有仓库的读者也可以直接[运行完整示例](#运行完整示例)。

~~~sh
go install github.com/1111mp/nestix/cmd/nestix@v0.3.0
nestix new lesson18
cd lesson18
~~~

保留生成的 `main.go`，将 `app.module.go` 全部替换为下面的代码。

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

type MethodFilter struct{}

func (f *MethodFilter) Catch(_ context.Context, err error) (*route.Error, bool) {
	if e, ok := errors.AsType[*Conflict](err); ok && e.Kind == "duplicate" {
		return &route.Error{Status: 409, Code: "DUPLICATE"}, true
	}
	return nil, false
}

// @Controller /orders
type Orders struct{}
type Input struct {
	Kind string `uri:"kind"`
}

// @GET /:kind
// @UseFilters MethodFilter
func (*Orders) Get(_ context.Context, in Input) (string, error) {
	return "", fmt.Errorf("save: %w", &Conflict{Kind: in.Kind})
}

var AppModule = nestix.Module{Controllers: []any{Orders{}}}
~~~

`@UseFilters MethodFilter` 只作用于 `Get`。请求失败后，框架调用 `Catch`。

- `errors.AsType` 能沿错误链找到被 `%w` 包装的 `*Conflict`。
- 返回响应和 `true` 表示已经处理，框架负责写入响应。
- 返回 `nil, false` 表示放行，让下一个过滤器尝试。没有人处理时使用默认错误响应。

运行 `nestix dev`，保存文件后会自动热更新。未启动 dev 时，可单独运行 `nestix generate` 检查生成结果。

另开终端执行下面两条请求。新项目的入口设置了 `/api` 前缀。

~~~sh
curl -i http://localhost:8080/api/orders/duplicate
curl -i http://localhost:8080/api/orders/locked
~~~

第一条返回 409 和 `{"code":"DUPLICATE"}`。第二条返回 500 和 `{"code":"INTERNAL"}`，因为当前只处理重复订单。

## 选择绑定范围

### 方法和控制器

如果所有订单接口都要处理锁定错误，在同一文件中添加下面的类型，并用末尾的声明替换原来的 `Orders` 声明。保留方法上的注解。

~~~go
type OrderFilter struct{}

func (*OrderFilter) Catch(_ context.Context, err error) (*route.Error, bool) {
	if e, ok := errors.AsType[*Conflict](err); ok && e.Kind == "locked" {
		return &route.Error{Status: 409, Code: "ORDER_LOCKED"}, true
	}
	return nil, false
}

// @Controller /orders
// @UseFilters OrderFilter
type Orders struct{}
~~~

再次请求 `/api/orders/locked`，现在会得到 409 和 `{"code":"ORDER_LOCKED"}`。重复订单仍由方法处理。

### 全局绑定

全应用共用一条规则时，按依赖来源选择一种注册方式。

**自己创建实例**时，在 `main.go` 的 `app.Listen` 之前调用 `app.UseGlobalFilters`。下面这段代码需要导入 `context` 和 `github.com/1111mp/nestix/route`。

~~~go
app.UseGlobalFilters(route.Catch[route.PanicError](func(context.Context, route.PanicError) *route.Error {
	return &route.Error{Status: 500, Code: "REQUEST_FAILED"}
}))
~~~

**需要模块注入依赖**时，在 `app.module.go` 中添加以下定义并替换原来的 `AppModule`。工厂从声明模块获取 `Policy`，将剩余的订单冲突统一映射为 409。两种全局方式可以同时使用。

~~~go
type Policy struct{ Status int }

func NewPolicy() *Policy { return &Policy{Status: 409} }

func NewGlobalFilter(p *Policy) route.ExceptionFilter {
	return route.Catch[*Conflict](func(context.Context, *Conflict) *route.Error {
		return &route.Error{Status: p.Status, Code: "CONFLICT"}
	})
}

var AppModule = nestix.Module{
	Controllers: []any{Orders{}},
	Providers:   []any{NewPolicy, nestix.GlobalFilter(NewGlobalFilter)},
}
~~~

## 哪些依赖需要注册？

这里的 MethodFilter 和 OrderFilter 都不用写入 Providers。同包公开具体结构体可由宿主模块自动构造，同一模块复用。已有唯一可见注册时优先复用它。跨包可用[类型别名或限定名](guards.md#跨包组件)自动构造。需要自定义工厂时请注册工厂。

字段依赖仍须由本模块、直接导入模块的导出或全局导出提供。删除 NewPolicy 后生成会失败。模块内的 GlobalFilter 由声明模块解析依赖，相当于 NestJS 的 APP_FILTER。单独设置 Global 只共享导出。

局部过滤器也可以复用同一个策略。将空结构体替换为以下定义，再把方法中固定的 `Status: 409` 改成 `Status: f.Policy.Status`。共享实例上不要保存请求状态。

~~~go
type MethodFilter struct {
	Policy *Policy `inject:""`
}
~~~

## 多个 Filter 怎么匹配？

请求按以下顺序尝试，第一位返回 `true` 的过滤器决定最终响应。

1. 方法上的 `@UseFilters`
2. 控制器上的 `@UseFilters`
3. 入口注册的 `app.UseGlobalFilters`
4. 模块注册的 `nestix.GlobalFilter`

同一组从后往前匹配。若使用 `route.Catch[error]` 兜底，把它放在同组最前面，给更具体的规则优先处理的机会。

## 默认处理与安全边界

普通错误无人匹配时继续走 [SetErrorMapper](errors.md) 和默认响应。Guard 拒绝、绑定校验失败、拦截器和控制器返回的错误均可处理。拦截器已经消化的错误不会再次分派。

只返回 400–599 和非空公开码，不要回传 err.Error()。框架统一写响应，已写入的内容不再覆盖。命中后返回 nil、非法响应或过滤器自身 panic 均直接返回 500 INTERNAL。请求 panic 只提供 PanicError，未匹配时直接返回 500 INTERNAL。

与 [NestJS](https://docs.nestjs.com/exception-filters) 的异常类匹配不同，Go 使用错误链和类型匹配。未知路径以 `route.NotFoundError` 进入普通全局 Filter，无人接受时返回 `404 {"code":"NOT_FOUND"}`。中间件 panic 仅尝试普通全局 Filter，不使用方法/控制器 Filter，也不创建 endpoint Scope。请求级全局 Filter 不参与 middleware 和未知路径处理，启动时会提示；启动错误不进入 Filter。详见[中间件异常边界](middleware.md#panic-与全局-filter)。

## 成功响应编码失败

Controller 返回成功值后，如果 JSON 编码失败或自定义 `MarshalJSON` panic，响应尚未提交时会以 `*route.ResponseEncodingError` 进入同一 endpoint 的 Filter 链。注册方式不变，例如：

```go
app.UseGlobalFilters(route.Catch(func(ctx context.Context, err *route.ResponseEncodingError) *route.Error {
    // err.Cause 仅供可信诊断，不直接返回给客户端。
    return &route.Error{Status: 500, Code: "RESPONSE_ENCODING_FAILED"}
}))
```

`Cause` 保存原始编码 error；编码器 panic 只提供 `route.PanicError`，不暴露原始 panic 值。该分类没有 `Unwrap`：编码器包装的业务错误不会意外命中 `Catch[*route.Error]`。需要诊断时显式检查 Cause。

没有 Filter 接受时，保持 `500 INTERNAL`，绕过业务 SetErrorMapper。Filter 明确接受后仍可返回自己选择的安全状态码和公开码。已有 `Catch[error]` 现在会收到这类错误，升级时检查其是否把内部失败错误地映射成业务 4xx。

分派前会移除旧内容类型、长度、压缩、下载、范围、传输及 Location 头，保留追踪等其他头；静态成功响应头在编码成功后才应用。Filter 自身失败不重新分派，已提交后的编码或写入失败不追加错误响应。编码阶段沿用执行链返回的 ctx，Scope 仍有效，但 Interceptor 创建的事务、span 或 deadline 可能已经结束。

## 运行完整示例

[示例 18](../../examples/18-filters/README.md) 同时使用四种绑定，并增加了成功、未知错误和 panic 分支。先停止之前的服务，回到仓库根目录执行以下命令。

~~~sh
cd examples/18-filters
nestix dev
~~~

也可以在新项目中完整替换 [app.module.go](../../examples/18-filters/app.module.go) 和 [main.go](../../examples/18-filters/main.go)，运行 `nestix dev`。示例入口没有设置 `/api` 前缀。另开终端验证。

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

按输出顺序，六次请求分别验证成功响应、方法、控制器、模块全局、默认回退和入口全局处理。

**验证同层顺序**时，请修改自己项目里的完整示例。为了观察两个过滤器同时匹配的效果，示例中的 `OrderFilter` 也接受 `duplicate`。把方法注解改成 `@UseFilters OrderFilter, MethodFilter`，重复订单返回 `DUPLICATE`。交换两个名字后再请求，结果变成 `ORDER_LOCKED`。实际业务中建议沿用前面只匹配锁定错误的写法。

## 统一未知路径的响应

在应用入口注册普通全局 Filter，即可统一未匹配 URL 的错误码：

~~~go
app.UseGlobalFilters(route.Catch[route.NotFoundError](
    func(context.Context, route.NotFoundError) *route.Error {
        return &route.Error{Status: 404, Code: "API_NOT_FOUND"}
    },
))
~~~

此时请求没有对应的控制器或方法，`ExecutionContext.HasHandler()` 为 false。只匹配普通全局 Filter，不构造请求级依赖，也不调用业务错误映射器。catch-all Filter 同样可以接管，应注意不要把所有未知路径改成 500。Filter 不接受时默认返回 404 NOT_FOUND；Filter 自身失败安全兜底为 500，不重复分派。全局 middleware 已 Abort 或提交响应时不再生成 404；路径范围与 Gin NoRoute 一致，包括全局前缀之外的未知路径。
