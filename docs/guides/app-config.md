# 应用配置

## 部署时切换问候语，不改代码

同一个程序在不同环境里可能使用不同的前缀。把这项差异放在环境变量里，在启动时读取一次。没有设置时使用 Hello，显式设置为空时阻止启动。这样部署配置出错会立即暴露，控制器也不必在每次请求时查询系统环境。

[完整项目](../../examples/14-app-config/README.md) · [接入已有项目](#接入已有项目)

## 创建练习项目

准备 Go 1.26.4 或更高版本，确保 Go 安装的命令在 PATH 中。以下命令在存放项目的目录执行。每章使用独立目录，已安装相同版本的 CLI 可跳过第一行。

~~~sh
go install github.com/1111mp/nestix/cmd/nestix@v0.1.3-0.20261228025118-209d111e3e0c
nestix new lesson14
cd lesson14
~~~

下面的路径相对于这个新目录。已有文件用整段代码替换，新文件按标题创建。保留脚手架生成的 go.mod、go.sum 和 nestix.yaml。

## 声明变量名、默认值和约束

### 新建 `settings.go`

字段名 Prefix 给 Go 代码用，env 标签给部署者用。只有变量不存在时才会采用 default。读取到空字符串时，required 会拒绝这个值。NewSettings 把加载结果和错误一起交回应用。

~~~go
package main

import (
	"github.com/1111mp/nestix/appconfig"
)

type Settings struct {
	Prefix string `env:"HELLO_PREFIX" default:"Hello" validate:"required"`
}

func NewSettings(lookup appconfig.Lookup) (*Settings, error) {
	return appconfig.Load[Settings](lookup)
}
~~~

## 定义接收请求的方法

### 新建 `controller.go`

给控制器增加导出的 Settings 指针字段。空的 inject 标签要求框架按类型填入配置。在方法中访问 Prefix 时，读取的是启动时通过校验的配置。

~~~go
package main

import (
	"context"
)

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

## 把功能接到应用里

把函数本身放进 Providers。框架提供 lookup 并调用它，不需要自己构造 Lookup，也不用同时注册 Settings{}。

### 替换 `app.module.go`

~~~go
package main

import (
	"github.com/1111mp/nestix"
)

var AppModule = nestix.Module{
	Providers:   []any{NewSettings},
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
# 200 "Hello, Ada!"
~~~

## 动手改一次

停止后用 HELLO_PREFIX=Hola 重新启动，预期 "Hola, Ada!"。显式传空值会触发 required，删除变量可恢复默认值。修改环境变量后需要重启进程。

每次先按 Ctrl+C 停止前一个进程。第一条演示启动失败，第二条用于恢复后重试上面的请求。

~~~sh
HELLO_PREFIX='' nestix dev
HELLO_PREFIX=Hola nestix dev
~~~

运行中的 `nestix dev` 会在保存源码后自动热更新。未运行 dev 时，可在项目根目录单独执行 `nestix generate` 检查生成结果，它不会启动 HTTP 服务。

## 接入已有项目

把 `settings.go` 放入业务模块所在包，在该模块的 `Providers` 追加 `NewSettings`。把示例中的 Settings 字段连同标签复制给需要配置的控制器或服务。环境变量由启动进程提供，不用写进 nestix.yaml。

## 声明配置

下面是独立的订单配置示例，可整体替换 settings.go，同时将控制器中返回问候语的整行改为 `return "Hello, " + in.Name + "!", nil`。不要返回 Token。在业务模块中声明结构体和构造函数，把 NewSettings 放入模块的 Providers。配置读取函数 `appconfig.Lookup` 由当前 App 提供，放在显式 Provider 的第一个参数，其他参数仍按模块依赖解析。无需额外注册 Lookup。

~~~go
package main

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

默认使用 os.LookupEnv。在上面的订单配置练习中，把 main.go 中的 `app := nestix.New(AppModule)` 这一行替换为下方整段，保留后面的前缀设置和 Listen 调用。自定义函数返回缺失时直接走字段默认值，不会继续读取进程环境。传入 nil 可恢复默认读取方式。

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
