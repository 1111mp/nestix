# Guard 与请求身份

## 保护一个接口

Guard 决定请求能否进入业务。让带演示令牌的访客通过，其他人收到 401。

[示例 10](../../examples/10-guards/README.md) · [完整 main.go](../../examples/10-guards/main.go) · [所有指南](README.md)

## 第一步，编写处理逻辑

给 TokenGuard 实现 CanActivate。读取唯一的 Authorization 头。成功时返回原上下文，失败时返回带状态码的错误。固定字符串只用于本地教学，真实应用需验证凭据来源、有效期和权限。

下面两段依次组成同一个 `main.go`。示例已经包含完整代码，可以直接运行。

~~~go
package main

import (
	"context"
	"github.com/1111mp/nestix"
	"github.com/1111mp/nestix/route"
	"log"
	"net/http"
)

type TokenGuard struct{}

func (*TokenGuard) CanActivate(ctx context.Context, h http.Header) (context.Context, error) {
	if len(h.Values("Authorization")) != 1 || h.Get("Authorization") != "Bearer demo" {
		return nil, &route.Error{Status: 401, Code: "UNAUTHORIZED"}
	}
	return ctx, nil
}

// @Controller /hello
type Controller struct{}
type Input struct {
	Name string `uri:"name" binding:"required"`
}

// @GET /:name
// @UseGuards TokenGuard
func (c *Controller) Hello(_ context.Context, in Input) (string, error) {
	return "Hello, " + in.Name + "!", nil
}
~~~

## 第二步，接入应用

将 TokenGuard{} 加入模块 Providers，再把 @UseGuards TokenGuard 放在目标方法上。移到 Controller 注解旁可保护整个控制器。只注册 Provider 不会自动保护接口。

~~~go
var AppModule = nestix.Module{
	Providers:   []any{TokenGuard{}},
	Controllers: []any{Controller{}},
}

func main() {
	app := nestix.New(AppModule)
	app.SetGlobalPrefix("/api")

	if err := app.Listen(":8080"); err != nil {
		log.Fatal(err)
	}
}
~~~

## 运行并验证

在 Nestix 仓库根目录执行（macOS / Linux，Go 1.26.4+、Python 3.10+、curl）。首次运行需要下载依赖。一次只启动一个示例，看到 Ready 后保留终端。

~~~sh
python3 examples/run.py 10-guards
~~~

另开终端执行。注释列出预期状态码和正文。

~~~sh
curl -i http://127.0.0.1:8080/api/hello/Ada
# 401 {"code":"UNAUTHORIZED"}
curl -i -H 'Authorization: Bearer demo' http://127.0.0.1:8080/api/hello/Ada
# 200 "Hello, Ada!"
~~~

## 动手改一次

把 demo 改为 guest，应收到 401。若无凭据也能成功，先检查注解是否紧贴方法，以及保存后开发服务是否成功重启。

运行时修改终端显示的临时副本，保存后 dev 会自动热更新。退出后副本会删除。要保留练习，修改仓库里的示例再重新运行。未运行 dev 时，可在[已激活的持久副本](../../examples/README.md#本地预览--local-preview)中单独执行 `nestix generate` 检查生成结果。

## 声明顺序

1. 在入口调用 `app.UseGuards(first, second)` 传入全局实例。可多次追加，作用于所有已匹配的控制器方法，包括登录方法。全局检查无法读取后续认证才会产生的身份。
2. 控制器上的注解按书写顺序追加到全局链之后。
3. 方法上的注解继续追加。空声明是生成错误，不能重置上层约束。同一个 Guard 多次出现就执行多次。

例如，以下写操作先检查 Cookie 会话，再检查租户权限，最后检查管理员权限与 CSRF 令牌。

~~~go
// @Controller /orders
// @UseGuards CookieSessionGuard, TenantGuard
type Management struct {
    Service *OrderService `inject:""`
}

// @DELETE /:id
// @UseGuards AdminGuard
func (c *Management) Delete(ctx context.Context, in deleteInput) (result, error) {
    return c.Service.view(ctx)
}
~~~

如果控制器已要求 Cookie，方法追加 Bearer 后，两项认证都要通过。需要不同方法分别只认一种凭据时，像 [Shop 的 Protected](../../examples/08-shop/internal/orders/secure.go) 一样把完整的认证和授权链写在各自方法上。权限检查读取本次认证生成的身份，不合并另一种凭据的权限。

## 实现与注入

实现 `route.Guard`，方法签名如下。请求头按只读使用。Guard 无法从参数读取请求体。

~~~go
func (*TenantGuard) CanActivate(ctx context.Context, _ http.Header) (context.Context, error) {
    if !auth.Current(ctx).Tenant {
        return nil, &route.Error{Status: 403, Code: "FORBIDDEN"}
    }
    return ctx, nil
}
~~~

- 注解按当前模块的 Provider 结果类型名解析，指针使用基础类型名。支持显式构造、自动构造和模块发现。多个请求共享 Fx 实例，请勿把身份写入实例字段。
- 跨模块使用直接导入模块导出的具名接口。例见 [CookieSessionGuard](../../examples/08-shop/internal/orders/auth/session.go)。导出接口本身须包含 Guard 方法。找不到可见名称、名称歧义、签名不符时，两种布局都会在生成阶段报告注解位置。
- 成功时返回原上下文或通过 `context.WithValue` 派生的新上下文，保留取消信号与截止时间。使用包内私有键保存身份，后续 Guard 和控制器从上下文读取。
- 首个错误会停止整条链，跳过读取请求体、绑定、校验和业务调用，进入[错误处理](errors.md)。示例对未认证返回 401，权限不足返回 403。panic 或返回两个 nil 时返回 500。

## 与 [NestJS Guards](https://docs.nestjs.com/guards) 对照

Nestix 用返回的 context 传递身份。示例 08 中仅带 Cookie 请求 `/api/orders/open` 会得到 401，携带 demo-guest 的 Bearer 则得到 403。前者要检查凭据类型，后者要检查权限。删除订单还要使用同一次登录取得的 CSRF 令牌。

返回[请求生命周期](request-lifecycle.md) · [应用开发指南](README.md)

---

[指南目录](README.md) · 上一篇 [参数绑定与校验](binding.md) · 下一篇 [拦截器](interceptors.md)
