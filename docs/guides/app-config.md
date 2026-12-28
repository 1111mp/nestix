# 应用配置

## 从环境变量读取问候语

让不同环境使用不同问候语。启动时读取一次配置，控制器只使用已经校验过的 Settings。

[示例 14](../../examples/14-app-config/README.md) · [完整 main.go](../../examples/14-app-config/main.go) · [所有指南](README.md)

## 第一步，编写处理逻辑

在 Settings 上用 env 指定变量名，用 default 设置缺省值，用 validate 声明约束。NewSettings 接收框架提供的读取函数，直接返回 Load 的结果。

下面两段依次组成同一个 `main.go`。示例已经包含完整代码，可以直接运行。

~~~go
package main

import (
	"context"
	"github.com/1111mp/nestix"
	"github.com/1111mp/nestix/appconfig"
	"log"
)

type Settings struct {
	Prefix string `env:"HELLO_PREFIX" default:"Hello" validate:"required"`
}

func NewSettings(lookup appconfig.Lookup) (*Settings, error) {
	return appconfig.Load[Settings](lookup)
}

// @Controller /hello
type Controller struct {
	Settings *Settings `inject:""`
}
type Input struct {
	Name string `uri:"name" binding:"required"`
}

// @GET /:name
func (c *Controller) Hello(_ context.Context, in Input) (string, error) {
	return c.Settings.Prefix + ", " + in.Name + "!", nil
}
~~~

## 第二步，接入应用

在 Providers 注册 NewSettings，给 Controller 加带 inject 标签的 Settings 字段。在方法中读取 c.Settings.Prefix。

~~~go
var AppModule = nestix.Module{
	Providers:   []any{NewSettings},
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
python3 examples/run.py 14-app-config
~~~

另开终端执行。注释列出预期状态码和正文。

~~~sh
curl -i http://127.0.0.1:8080/api/hello/Ada
# 200 "Hello, Ada!"
~~~

## 动手改一次

停止后用 HELLO_PREFIX=Hola 重新启动，预期 "Hola, Ada!"。显式传空值会触发 required，删除变量可恢复默认值。修改环境变量后需要重启进程。

每次先按 Ctrl+C 停止前一个进程。第一条演示启动失败，第二条用于恢复后重试上面的请求。

~~~sh
HELLO_PREFIX='' python3 examples/run.py 14-app-config
HELLO_PREFIX=Hola python3 examples/run.py 14-app-config
~~~

运行时修改终端显示的临时副本，保存后 dev 会自动热更新。退出后副本会删除。要保留练习，修改仓库里的示例再重新运行。未运行 dev 时，可在[已激活的持久副本](../../examples/README.md#本地预览--local-preview)中单独执行 `nestix generate` 检查生成结果。

## 声明配置

在业务模块中声明结构体和构造函数，把 NewSettings 放入模块的 Providers。配置读取函数 `appconfig.Lookup` 由当前 App 提供，放在显式 Provider 的第一个参数，其他参数仍按模块依赖解析。无需额外注册 Lookup。

~~~go
import "github.com/1111mp/nestix/appconfig"

type Settings struct {
    Token string `env:"ORDERS_TOKEN" validate:"required"`
    Port  int    `env:"ORDERS_BACKEND_PORT" default:"8080" validate:"min=1,max=65535"`
    Debug bool   `env:"ORDERS_DEBUG" default:"false"`
}

func NewSettings(lookup appconfig.Lookup) (*Settings, error) {
    return appconfig.Load[Settings](lookup)
}
~~~

- 只读取显式声明 env 的顶层导出字段。支持字符串、布尔、有符号和无符号十进制整数。无标签和 `env:"-"` 跳过读取。整数按字段位宽检查溢出。
- 键缺失时使用 default，再缺失则保留零值。显式空字符串会覆盖默认值。空字符串可用于普通字符串字段，无法转换成数字或布尔值。
- 赋值后用 validator 的 validate 标签校验整个结构体。required 拒绝零值，包括 false 和 0。端口范围由字段标签声明，上例配置的是后端服务端口，HTTP 监听地址仍由 App.Listen 指定。
- 读取和校验发生在启动时。失败时 Load 返回 nil 和只含字段名、原因的错误，App.Listen 仅显示配置诊断，可通过 errors.As 追溯 *appconfig.Error。请直接返回该错误，避免自行记录密钥或整个配置。更改环境变量后重新启动应用。

## 测试独立配置

默认使用 os.LookupEnv。在 Listen 前可用下列方式替换当前应用的读取函数。自定义函数返回缺失时直接走字段默认值，不会继续读取进程环境。传入 nil 可恢复默认读取方式。

~~~go
app := nestix.New(AppModule)
values := map[string]string{"ORDERS_TOKEN": "test-only"}
app.SetConfigLookup(func(key string) (string, bool) {
    value, ok := values[key]
    return value, ok
})
~~~

---

[指南目录](README.md) · 上一篇 [请求生命周期](request-lifecycle.md) · 下一篇 [CLI 配置](configuration.md)
