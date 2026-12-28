# Provider 初始化错误

## 让初始化失败阻止启动

服务只支持英语和法语。若部署时填错语言，希望应用在接收请求前就给出诊断。

[示例 15](../../examples/15-provider-errors/README.md) · [完整 main.go](../../examples/15-provider-errors/main.go) · [所有指南](README.md)

## 第一步，编写处理逻辑

让 NewGreeting 返回 (*Greeting, error)。支持的语言返回可用实例和 nil，其他值返回 nil 和可操作的错误，不要在构造函数中退出进程。

下面两段依次组成同一个 `main.go`。示例已经包含完整代码，可以直接运行。

~~~go
package main

import (
	"context"
	"errors"
	"github.com/1111mp/nestix"
	"log"
	"os"
)

type Greeting struct{ Prefix string }

func NewGreeting() (*Greeting, error) {
	lang := os.Getenv("HELLO_LANGUAGE")
	switch lang {
	case "", "en":
		return &Greeting{Prefix: "Hello"}, nil
	case "fr":
		return &Greeting{Prefix: "Bonjour"}, nil
	default:
		return nil, errors.New("HELLO_LANGUAGE must be en or fr")
	}
}

// @Controller /hello
type Controller struct {
	Greeting *Greeting `inject:""`
}
type Input struct {
	Name string `uri:"name" binding:"required"`
}

// @GET /:name
func (c *Controller) Hello(_ context.Context, in Input) (string, error) {
	return c.Greeting.Prefix + ", " + in.Name + "!", nil
}
~~~

## 第二步，接入应用

把构造函数放入 Providers，控制器注入 *Greeting。入口检查 Listen 返回的错误，这样启动失败不会被忽略。

~~~go
var AppModule = nestix.Module{
	Providers:   []any{NewGreeting},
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
python3 examples/run.py 15-provider-errors
~~~

另开终端执行。注释列出预期状态码和正文。

~~~sh
curl -i http://127.0.0.1:8080/api/hello/Ada
# 200 "Hello, Ada!"
~~~

## 动手改一次

停止后用 HELLO_LANGUAGE=es 启动，查看启动错误，此时没有可用接口。换成 fr 再启动，预期 "Bonjour, Ada!"。若仍收到旧响应，检查是否有另一个进程占用 8080。

每次先按 Ctrl+C 停止前一个进程。第一条演示启动失败，第二条用于恢复后重试上面的请求。

~~~sh
HELLO_LANGUAGE=es python3 examples/run.py 15-provider-errors
HELLO_LANGUAGE=fr python3 examples/run.py 15-provider-errors
~~~

运行时修改终端显示的临时副本，保存后 dev 会自动热更新。退出后副本会删除。要保留练习，修改仓库里的示例再重新运行。未运行 dev 时，可在[已激活的持久副本](../../examples/README.md#本地预览--local-preview)中单独执行 `nestix generate` 检查生成结果。

## 何时返回错误

可预先检查的依赖缺失或配置不支持时，在构造阶段返回错误。单次查询找不到记录时，让方法返回业务错误，参见[错误映射](errors.md)。不要把凭据放进诊断信息。

---

[指南目录](README.md) · 上一篇 [跨模块注入](components.md) · 下一篇 [请求生命周期](request-lifecycle.md)
