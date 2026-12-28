# 02 · 控制器

沿用 01 的[显式注册](app.module.go)，把固定的 world 改为路径参数。

[控制器](controller.go) 的 `@Controller /hello` 与 `@GET /:name` 组合成路径。`uri:"name"` 把参数绑定到导出字段 Name。把 Ada 换成 Lin，响应会跟着变化。

## 运行

先按[示例索引](../README.md)准备本地预览 CLI。在已激活的终端从 `~/nestix-examples` 运行以下命令。按 Ctrl+C 停止。

~~~sh
cd examples/02-controller
nestix dev
~~~

另开终端请求，预期 HTTP 200。

~~~sh
curl -i http://127.0.0.1:8080/api/hello/Ada
# "Hello, Ada!"
~~~

## 动手验证

在示例副本中，将 `controller.go` 中的 `@GET /:name` 改为 `@GET /guest/:name`。任选一种方式验证，完成后恢复原代码并保存。

- **热更新**　保持 `nestix dev` 运行，保存修改。等服务重启成功后，把上面 curl 命令中的路径换成 `/api/hello/guest/Ada`，应返回原来的问候语。
- **只检查装配**　未运行 dev 时，在副本根目录执行 `nestix generate`，查看生成文件中的新路径 `/hello/guest/:name`。生成文件位于 `.nestix/generated/assembly.go`。

## 可选练习 · 中间件

恢复原路由后，在示例副本的 `main.go` 中导入 `"github.com/gin-gonic/gin"`，把以下代码放在 `app.Listen` 前。

~~~go
app.Use(func(c *gin.Context) {
    c.Header("X-Example", "hello")
    c.Next()
})
app.UseFor("GET", "/hello/:name", func(c *gin.Context) {
    if c.Param("name") == "blocked" {
        c.AbortWithStatusJSON(403, gin.H{"code": "BLOCKED"})
        return
    }
    c.Next()
})
~~~

直接运行 `nestix dev`。下列请求都带有响应头 `X-Example: hello`，第一个返回 200，第二个返回 403 和 `{"code":"BLOCKED"}`。

~~~sh
curl -i http://127.0.0.1:8080/api/hello/Ada
curl -i http://127.0.0.1:8080/api/hello/blocked
~~~

更多细节见[中间件指南](../../docs/guides/middleware.md)。

## 可选练习 · 拦截器

在原始 `main.go` 中增加导入 `"context"` 和 `"github.com/1111mp/nestix/route"`，在 `app.Listen` 前注册以下函数。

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

继续练习[短路和错误传播](../../docs/guides/interceptors.md)。
