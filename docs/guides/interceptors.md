# 拦截器

## 给成功结果套上统一的 data 字段

前端希望拿到 `{"data":"Hello, Ada!"}`，但控制器已经返回字符串。拦截器能在方法执行前后运行代码，并拿到下游的结果和错误。把包装逻辑放在这里，控制器仍然可以直接返回字符串，错误也可以继续走原来的处理流程。

[完整项目](../../examples/12-interceptors/README.md) · [接入已有项目](#接入已有项目)

## 创建练习项目

准备 Go 1.26.4 或更高版本，确保 Go 安装的命令在 PATH 中。以下命令在存放项目的目录执行。每章使用独立目录，已安装相同版本的 CLI 可跳过第一行。

~~~sh
go install github.com/1111mp/nestix/cmd/nestix@v0.1.3-0.20261228025118-209d111e3e0c
nestix new lesson12
cd lesson12
~~~

下面的路径相对于这个新目录。已有文件用整段代码替换，新文件按标题创建。保留脚手架生成的 go.mod、go.sum 和 nestix.yaml。

## 只包装成功的返回值

### 新建 `interceptor.go`

调用 `next()` 时才会执行后续拦截器、绑定校验和控制器。先判断 err，失败就原样交还，避免把错误包装成成功数据。成功时用 map 增加 data 字段，最后由框架统一编码成 JSON。

~~~go
package main

import (
	"context"

	"github.com/1111mp/nestix/route"
)

func wrap(ctx context.Context, next route.Next) (any, error) {
	value, err := next()
	if err != nil {
		return nil, err
	}
	return map[string]any{"data": value}, nil
}
~~~

## 定义接收请求的方法

### 新建 `controller.go`

保持 Hello 返回普通字符串。稍后通过删除一行注册代码，就能看到同一个控制器返回两种不同的 JSON 结构。

~~~go
package main

import (
	"context"
)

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

## 把功能接到应用里

在入口用 UseInterceptorsFor 选择要转换的接口。注册路径是控制器路径和方法路径的组合，客户端请求才包含 /api 和实际姓名。

### 替换 `app.module.go`

~~~go
package main

import (
	"github.com/1111mp/nestix"
)

var AppModule = nestix.Module{
	Controllers: []any{Controller{}},
}
~~~

### 替换 `main.go`

~~~go
package main

import (
	"log"

	"github.com/1111mp/nestix"
)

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

在项目根目录启动服务。如果上一章还在运行，先在原终端按 Ctrl+C 释放 8080 端口。

~~~sh
nestix dev
~~~

看到 Ready 后保留这个终端，在第二个终端执行以下请求。注释给出预期状态码和正文。

~~~sh
curl -i http://127.0.0.1:8080/api/hello/Ada
# 200 {"data":"Hello, Ada!"}
~~~

## 动手改一次

暂时删除注册行，响应会变回 "Hello, Ada!"。恢复后将 data 改为 result，确认控制器无需改动。

运行中的 `nestix dev` 会在保存源码后自动热更新。未运行 dev 时，可在项目根目录单独执行 `nestix generate` 检查生成结果，它不会启动 HTTP 服务。

## 接入已有项目

复制 `interceptor.go` 到入口所在包。在 Listen 前加 `app.UseInterceptorsFor("GET", "/hello/:name", wrap)`，换成目标方法和不含全局前缀的路径模板。若所有接口都遵循同一种响应格式，改用 `app.UseInterceptors(wrap)`。只选一种，否则结果会嵌套两层 data。

## Next 的使用边界

[route.Next](../../route/interceptor.go) 只在本次调用内同步使用。重复调用会返回同一份结果和错误，下游 panic 时再次调用也会重现 panic。不要用它重试业务、保存在共享变量里或传给后台 goroutine。拦截器可被并发调用，请用局部变量保存本次请求的数据，并将收到的 ctx 传给需要感知取消的操作。

[NestJS Interceptors](https://docs.nestjs.com/interceptors) 用 Observable 处理结果。Nestix 使用 Go 的返回值和 error。绑定或校验失败时，控制器不会执行，错误会从 `next()` 逆序传回。原样返回错误可保留默认的 400、413 或 415 响应。详见[请求生命周期](request-lifecycle.md)。

## 由模块注入拦截器（开发版）

以下 API 需要包含此功能的 Nestix 框架和 CLI。上方固定版本的练习继续使用函数注册。

例如，要让一个控制器使用模块提供的格式配置，在同包声明实现 `route.HTTPInterceptor` 的结构体。将 `Format{}` 放入模块的 `Providers`，并在控制器的 `@Controller` 旁添加 `// @UseInterceptors Envelope`。若只包装某个接口，就把它放在对应的 HTTP 方法注解旁。移除原有的 wrap 注册，避免重复包装。

~~~go
type Format struct{}

func (*Format) Wrap(value any) any { return map[string]any{"data": value} }

type Envelope struct {
    Format *Format `inject:""`
}

func (e *Envelope) Intercept(ctx context.Context, next route.Next) (any, error) {
    out, err := next()
    if err != nil {
        return nil, err
    }
    return e.Format.Wrap(out), nil
}
~~~

同包的 Envelope 可由宿主模块自动构造，也可显式注册工厂。跨包使用时，导入提供方模块并导出对应类型，再通过注解文件中的包名或别名引用它。框架在启动时构造实例，多次请求会并发使用它。

要覆盖整个应用，在静态或动态模块的 Providers 中添加 `nestix.GlobalInterceptor(Envelope{})` 或 `nestix.GlobalInterceptor(NewEnvelope)`。依赖从声明模块解析。已有函数可用 `app.UseGlobalInterceptors(wrap)` 注册，原来的 `app.UseInterceptors(wrap)` 仍然有效。

### 混用顺序

Guard 放行后按以下顺序进入，每次声明都会执行一次。

1. 模块全局拦截器。根模块优先，随后按导入广度和模块内声明顺序执行。
2. 应用全局函数。UseGlobalInterceptors 和 UseInterceptors 共用注册顺序。
3. 控制器的 @UseInterceptors。
4. 方法的 @UseInterceptors。两层注解均支持逗号列表和多行声明，按书写顺序执行。
5. UseInterceptorsFor 注册的精确路由函数。

最内层的 next 执行绑定、校验和控制器。结果或错误按相反顺序返回。任一层直接返回就会跳过剩余内层。仍未处理的错误交给[异常过滤器](filters.md)。

---

[指南目录](README.md) · 上一篇 [守卫](guards.md) · 下一篇 [依赖注入](dependency-injection.md)
