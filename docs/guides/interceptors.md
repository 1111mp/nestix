# 拦截器

## 统一成功响应

控制器只返回问候语，客户端却需要带 data 字段的对象。用拦截器集中完成转换。

[示例 12](../../examples/12-interceptors/README.md) · [完整 main.go](../../examples/12-interceptors/main.go) · [所有指南](README.md)

## 第一步，编写处理逻辑

写一个接收 route.Next 的函数。调用 next() 取得结果，先原样返回错误，再包装成功值。若遗漏 next()，参数校验和控制器都不会执行。

下面两段依次组成同一个 `main.go`。示例已经包含完整代码，可以直接运行。

~~~go
package main

import (
	"context"
	"github.com/1111mp/nestix"
	"github.com/1111mp/nestix/route"
	"log"
)

func wrap(ctx context.Context, next route.Next) (any, error) {
	value, err := next()
	if err != nil {
		return nil, err
	}
	return map[string]any{"data": value}, nil
}

// @Controller /hello
type Controller struct{}
type Input struct {
	Name string `uri:"name" binding:"required"`
}

// @GET /:name
func (c *Controller) Hello(_ context.Context, in Input) (string, error) {
	return "Hello, " + in.Name + "!", nil
}
~~~

## 第二步，接入应用

在 Listen 前用 UseInterceptorsFor 指定接口。想覆盖整个应用，把这一行替换成 app.UseInterceptors(wrap)。同时注册两次会产生两层 data。

~~~go
var AppModule = nestix.Module{
	Controllers: []any{Controller{}},
}

func main() {
	app := nestix.New(AppModule)
	app.SetGlobalPrefix("/api")
	app.UseInterceptorsFor("GET", "/hello/:name", wrap)
	if err := app.Listen(":8080"); err != nil {
		log.Fatal(err)
	}
}
~~~

## 运行并验证

在 Nestix 仓库根目录执行（macOS / Linux，Go 1.26.4+、Python 3.10+、curl）。首次运行需要下载依赖。一次只启动一个示例，看到 Ready 后保留终端。

~~~sh
python3 examples/run.py 12-interceptors
~~~

另开终端执行。注释列出预期状态码和正文。

~~~sh
curl -i http://127.0.0.1:8080/api/hello/Ada
# 200 {"data":"Hello, Ada!"}
~~~

## 动手改一次

暂时删除注册行，响应会变回 "Hello, Ada!"。恢复后将 data 改为 result，确认控制器无需改动。

运行时修改终端显示的临时副本，保存后 dev 会自动热更新。退出后副本会删除。要保留练习，修改仓库里的示例再重新运行。未运行 dev 时，可在[已激活的持久副本](../../examples/README.md#本地预览--local-preview)中单独执行 `nestix generate` 检查生成结果。

## Next 的使用边界

[route.Next](../../route/interceptor.go) 只在本次调用内同步使用。重复调用会返回同一份结果和错误，下游 panic 时再次调用也会重现 panic。不要用它重试业务、保存在共享变量里或传给后台 goroutine。拦截器可被并发调用，请用局部变量保存本次请求的数据，并将收到的 ctx 传给需要感知取消的操作。

[NestJS Interceptors](https://docs.nestjs.com/interceptors) 用 Observable 处理结果。Nestix 使用 Go 的返回值和 error。绑定或校验失败时，控制器不会执行，错误会从 `next()` 逆序传回。原样返回错误可保留默认的 400、413 或 415 响应。详见[请求生命周期](request-lifecycle.md)。

---

[指南目录](README.md) · 上一篇 [守卫](guards.md) · 下一篇 [依赖注入](dependency-injection.md)
