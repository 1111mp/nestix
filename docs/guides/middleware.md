# HTTP 中间件

在 `nestix.New` 之后、`app.Listen` 之前注册 Gin 中间件。可直接传入已有的 `gin.HandlerFunc`。控制器继续接收标准库的 `context.Context`，无需导入 Gin。完整操作见[示例 02](../../examples/02-controller/README.md)。

- `app.Use(handler...)` 对当前应用生效，包括未匹配的 404。Gin 自动重定向会绕过中间件。
- `app.UseFor("GET", "/hello/:name", handler...)` 精确匹配方法和控制器与方法组合后的路径模板。即使全局前缀是 `/api`，也不写这个前缀。方法或模板不存在、处理函数为 nil 或超过 Gin 链长度限制时，启动报错。
- 不注册时沿用原有行为。两种生成布局共用相同的运行时注册逻辑。

## 顺序与短路

全局中间件先进入，单路由中间件随后进入，同一层按注册顺序执行。调用 `c.Next()` 后，下游通过 [Guard](guards.md) 后完成绑定、校验、控制器调用和响应写入，再逐层逆序返回。需要设置响应头时请在 `c.Next()` 前操作。

拒绝请求时调用 `c.AbortWithStatusJSON(...)` 并立即 `return`。单独返回仍可能由 Gin 继续执行下游。短路后不会绑定或调用控制器，外层中间件仍可执行退出逻辑。

中间件 panic 时，框架在响应尚未提交时返回 500 和 `{"code":"INTERNAL"}`。已写出的响应保持原样。中间件自身不要在下游写出响应后追加正文。

## 请求上下文

从 `c.Request.Context()` 派生上下文，再通过 `c.Request = c.Request.WithContext(ctx)` 传给后续处理，保留客户端取消信号和截止时间。中间件可能并发运行，请将请求数据保存在请求内。
