# 拦截器

需要统一成功响应格式时，用拦截器处理控制器返回值。需要为所有请求设置响应头时，用[中间件](middleware.md)。需要在读取请求体之前检查身份时，用 [Guard](guards.md)。

## 把问候语包装成 JSON 对象

按[示例索引](../../examples/README.md)准备示例 02 的副本。在原始 `main.go` 中增加导入 `"context"` 和 `"github.com/1111mp/nestix/route"`，在 `app.Listen` 前注册以下函数。

~~~go
app.UseInterceptors(func(ctx context.Context, next route.Next) (any, error) {
    value, err := next()
    if err != nil {
        return nil, err
    }
    return map[string]any{"data": value}, nil
})
app.UseInterceptorsFor("GET", "/hello/:name", func(ctx context.Context, next route.Next) (any, error) {
    log.Print("hello")
    return next()
})
~~~

直接运行 `nestix dev`，请求 `curl http://127.0.0.1:8080/api/hello/Ada`。终端打印 hello，响应为 `{"data":"Hello, Ada!"}`。

路径模板不含全局前缀。Guard 放行后，全局拦截器先进入，路由拦截器随后进入，结果按相反顺序返回。将路由拦截器的 `return next()` 改成 `return "cached", nil` 即可跳过输入创建、绑定校验和控制器调用，外层仍会包装结果。只在当前调用中同步使用 `next()`，重复调用会复用首次结果。返回的错误交给[统一错误处理](../../docs/guides/errors.md)。

## 判断哪些代码会运行

全局函数是外层，路由函数是内层。同一层按注册顺序进入，按相反顺序返回。上例中只有 GET /hello/:name 打印 hello，其他通过 Guard 的请求也会使用全局包装。

- **命中缓存**。按上面的练习替换路由函数的返回语句，再请求 Ada，预期得到 `{"data":"cached"}`。短路仍会执行外层函数中 next 之后的逻辑。
- **业务失败**。将路由函数的返回语句改为 `return nil, &route.Error{Status: 409, Code: "CONFLICT"}`。用 `curl -i http://127.0.0.1:8080/api/hello/Ada` 验证状态为 409，正文为 `{"code":"CONFLICT"}`。外层先检查 err，避免把失败包装成成功。
- **启动失败**。检查函数是否为 nil，注册时使用的是否是 `/hello/:name`。实际 URL 中的前缀和具体姓名都不能写进模板。

## Next 的使用边界

[route.Next](../../route/interceptor.go) 只在本次调用内同步使用。重复调用会返回同一份结果和错误，下游 panic 时再次调用也会重现 panic。不要用它重试业务、保存在共享变量里或传给后台 goroutine。拦截器可被并发调用，请用局部变量保存本次请求的数据，并将收到的 ctx 传给需要感知取消的操作。

[NestJS Interceptors](https://docs.nestjs.com/interceptors) 用 Observable 处理结果。Nestix 使用 Go 的返回值和 error。绑定或校验失败时，控制器不会执行，错误会从 `next()` 逆序传回。原样返回错误可保留默认的 400、413 或 415 响应。详见[请求生命周期](request-lifecycle.md)。

---

[指南目录](README.md) · [上一篇 · Guard 与请求身份](guards.md) · [下一篇 · 混合参数绑定](binding.md)
