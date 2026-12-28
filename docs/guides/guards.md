# Guard 与请求身份

Guard 在全局和单路由中间件之后、创建输入 DTO 之前执行。认证和权限检查都用 `@UseGuards`。从[示例 08](../../examples/08-shop/README.md)运行 `nestix dev` 可以验证 Cookie 和 Bearer 两条独立的链。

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

[指南目录](README.md) · [上一篇 · HTTP 中间件](middleware.md) · [下一篇 · 拦截器](interceptors.md)
