# 控制 HTTP 成功响应

创建订单时，客户端希望收到 201 和订单编号。旧接口仍依赖 200。Nestix 保留所有方法（包括 POST）的默认 200 和 JSON 响应，按接口添加 `@HttpCode 201` 即可逐个迁移。升级前先检查客户端是否只接受 200。

## 接入已有项目

使用支持这些注解的同版本 CLI 和框架。在根模块所在的包中新建 `orders.go`，将 `Orders{}` 加入模块的 `Controllers`。示例使用端口 8080 和全局前缀 `/api`。

```go
package main

import "context"

// @Controller /orders
type Orders struct{}

type OrderInput struct{}

// @POST /create
// @HttpCode 201
// @Header Cache-Control private, no-store
// @Header X-Result created
func (*Orders) Create(context.Context, OrderInput) (int, error) {
    return 42, nil
}

// @GET /latest
// @Redirect /api/orders/current
func (*Orders) Latest(context.Context, OrderInput) (int, error) {
    return 0, nil
}

// @GET /current
func (*Orders) Current(context.Context, OrderInput) (int, error) {
    return 42, nil
}
```

在项目根目录启动开发服务。

```sh
nestix dev
```

在另一个终端执行以下请求。第一条返回 201、两个声明的响应头和正文 `42`。第二条返回 302，查看 `Location: /api/orders/current`。加上 `-L` 会跟随跳转，最终收到 200 和 `42`。

```sh
curl -i -H 'Content-Type: application/json' -d '{}' http://127.0.0.1:8080/api/orders/create
curl -i http://127.0.0.1:8080/api/orders/latest
```

## 注解限制

三种注解都写在方法的 HTTP 注释组中。生成时检查声明，手写 `route.Route.WithResponse(route.Response{...})` 在监听前检查配置。

- `@HttpCode` 只接受 200–299。204 和 205 跳过 JSON 编码，正文为空。需要返回错误时请使用[错误处理](errors.md)。
- `@Header 名称 值` 可写多行，名称不区分大小写且不能重复，值允许包含空格，禁止空值和换行。保留头为 `Content-Length`、`Transfer-Encoding`、`Content-Encoding`、`Content-Type`、`Connection`、`Trailer`、`Upgrade`、`Keep-Alive`、`TE`、`Proxy-Connection` 和 `Location`。
- `@Redirect /path [状态码]` 默认为 302，可选 301、302、303、307、308。它与 `@HttpCode` 互斥，两者都不能重复。只支持以单个斜杠开头的静态站内路径，可带查询串，需自行写入全局前缀。禁止外部 URL、双斜杠开头的地址、反斜杠和片段。返回值不能覆盖跳转目标，重定向正文由 Go 的 HTTP 实现决定。

## 何时写出响应

[拦截器](interceptors.md)退出后，框架按最终结果决定响应。拦截器短路并成功返回时也会应用方法的响应配置。中间件或拦截器已经写出响应时，框架不会追加正文。

错误和 panic 沿用[异常过滤器](filters.md)及默认错误处理，不写入成功头或跳转地址。普通 JSON 响应先编码，再设置成功头。编码失败直接返回 500 和 `{"code":"INTERNAL"}`，不会再次进入过滤器。中间件自行设置的头由中间件管理。

## 独立示例 · [23-http-response](../../examples/23-http-response/README.md)

用 curl 查看状态行和 X-Result 响应头。移除 @HttpCode 后，同一 POST 默认返回 200。示例只演示响应，不保存数据。

在仓库根目录执行 `cd examples/23-http-response && nestix dev` 可直接预览。要自己修改代码，在工作目录中执行以下命令，将下方完整代码保存为项目的 main.go，替换默认入口。

```sh
go install github.com/1111mp/nestix/cmd/nestix@v0.3.0
nestix new demo23
cd demo23
```

```go
package main

import (
	"context"
	"log"

	"github.com/1111mp/nestix"
)

// @Controller /demo
type Controller struct{}

// @POST /check
// @HttpCode 201
// @Header X-Result created
func (*Controller) Check(context.Context, struct{}) (string, error) { return "created", nil }

var DemoModule = nestix.Module{Controllers: []any{Controller{}}}

func main() {
	if err := nestix.New(DemoModule).Listen(":8080"); err != nil {
		log.Fatal(err)
	}
}
```

运行 `nestix dev`，另开终端验证。

```sh
curl -i -H 'Content-Type: application/json' -d '{}' http://localhost:8080/demo/check
```

预期状态码为 201，响应头 X-Result 为 created，JSON 正文为 `"created"`。运行中的 `nestix dev` 会在保存后自动重新生成并热更新。未启动开发服务时，可单独执行 `nestix generate`。
