# 动态模块（Dynamic modules）

假设你维护一个问候组件。一个项目固定用 Hello，另一个项目要从环境变量读取问候语。让组件提供两种注册方法，控制器就只需要调用同一个 Client.Hello。整个练习不需要数据库或 Redis。

[完整示例](../../examples/17-dynamic-modules/README.md)



## 创建练习项目

已有支持动态模块 的配套 CLI 时，在空目录执行以下命令。

~~~sh
nestix new shop
cd shop
~~~

跟随仓库源码练习时，改用下面这一组命令。它会在独立目录安装与源码匹配的 CLI 并创建同名空项目。需要 Go 1.26.4+、Python 3.10+ 和 macOS 或 Linux。在仓库根目录执行，忽略脚本打印的用户模块练习。

~~~sh
TRY_DIR="$HOME/nestix-modules-demo" sh scripts/try.sh
cd "$HOME/nestix-modules-demo/shop"
. ../activate
~~~

两条路径任选其一。保留 go.mod、go.sum 和 nestix.yaml。下面的路径均相对于 shop，缺少的目录直接新建。若提示 undefined: appconfig.ForRoot，先检查项目和 CLI 是否来自同一份支持该 API 的源码。

## 1. 编写可复用的模块

先看 ForRoot。调用方已经知道问候语，Value 将这份 Options 交给 newClient。Global 让其他业务模块无需重复导入，Exports 决定它们能拿到什么。这里只公开 *Client，Options 留在模块内部。

另一种入口 ForRootAsync 接收函数。T 代表函数所需的依赖，稍后我们用 *Settings。应用启动时先解析依赖，再调用函数得到 Options，最后创建客户端。这里的 Async 表示等待依赖就绪，无需启动 goroutine。

### 新建 `greeting/module.go`

~~~go
package greeting

import "github.com/1111mp/nestix"

type Options struct{ Prefix string }
type Client struct{ prefix string }

func newClient(o Options) *Client          { return &Client{prefix: o.Prefix} }
func (c *Client) Hello(name string) string { return c.prefix + ", " + name + "!" }

func ForRoot(o Options) nestix.Module {
	return nestix.Module{
		Global:    true,
		Providers: []any{nestix.Value(o), newClient},
		Exports:   []any{nestix.Export[*Client]()},
	}
}

func ForRootAsync[T any](factory func(T) (Options, error)) nestix.Module {
	return nestix.Module{
		Global:    true,
		Providers: []any{factory, newClient},
		Exports:   []any{nestix.Export[*Client]()},
	}
}
~~~

## 2. 在接口里使用客户端

Go 的 import 让编译器知道 greeting.Client 是什么类型。Nestix 的 Imports 管理模块之间的依赖。因为组件选择了全局导出，下面只需要 Go 的 import 和字段上的 inject 标签。

### 新建 `hello/module.go`

~~~go
package hello

import (
	"context"
	"shop/greeting"

	"github.com/1111mp/nestix"
)

var Module = nestix.Module{Controllers: []any{Controller{}}}

// @Controller /hello
type Controller struct {
	Client *greeting.Client `inject:""`
}

type Input struct {
	Name string `uri:"name" binding:"required"`
}

// @GET /:name
func (c *Controller) Hello(_ context.Context, in Input) (string, error) {
	return c.Client.Hello(in.Name), nil
}
~~~

## 3. 先用固定参数启动

根模块把组件和业务模块放在一起。入口为所有接口加上 /api 前缀。

### 替换 `app.module.go`

~~~go
package main

import (
	"shop/greeting"
	"shop/hello"

	"github.com/1111mp/nestix"
)

var AppModule = nestix.Module{
	Imports: []nestix.Module{
		greeting.ForRoot(greeting.Options{Prefix: "Hi"}),
		hello.Module,
	},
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

在项目根目录运行 `nestix dev`。另开终端执行以下命令。

~~~sh
curl http://localhost:8080/api/hello/Ada
~~~

应返回 `"Hi, Ada!"`。保持 dev 运行，保存下一步的文件后会自动生成代码并热更新。未运行 dev 时可以单独执行 `nestix generate`，它只生成代码，不启动服务。

## 4. 改成从配置读取

只替换根模块，控制器和组件都不用改。appconfig 提供 *Settings，Nestix 从 greetingOptions 的参数推断需要注入的类型。两个入口二选一，别把同一个客户端注册两次。

### 替换 `app.module.go`

~~~go
package main

import (
	"shop/greeting"
	"shop/hello"

	"github.com/1111mp/nestix"
	"github.com/1111mp/nestix/appconfig"
)

type Settings struct {
	Prefix string `env:"GREETING_PREFIX" default:"Hello" validate:"required"`
}

func greetingOptions(cfg *Settings) (greeting.Options, error) {
	return greeting.Options{Prefix: cfg.Prefix}, nil
}

var AppModule = nestix.Module{
	Imports: []nestix.Module{
		appconfig.ForRoot[Settings](),
		greeting.ForRootAsync(greetingOptions),
		hello.Module,
	},
}
~~~

再次请求同一地址，默认返回 `"Hello, Ada!"`。按 Ctrl+C 停止服务，在项目根目录的 .env 中添加一行 `GREETING_PREFIX=Hola`，重新运行 `nestix dev`。同一请求现在返回 `"Hola, Ada!"`。如果结果没变，检查终端是否已经设置了同名环境变量，它的优先级更高。

## 接入已有项目

复制 greeting 目录，把示例中的 shop/ 换成 go.mod 第一行的模块路径。在已有根模块的 Imports 里加入第 3 步的 greeting.ForRoot 调用，在现有控制器中加入 Client 字段，方法里调用 c.Client.Hello(name)。保留自己的入口和前缀。

已有配置时，改用第 4 步的 ForRootAsync，把 greetingOptions 的参数改成你项目的配置指针，读取对应字段，复用已有的配置注册。工厂返回错误时应用会在监听前停止。

## 为什么提示缺少依赖？

把两个入口中的 Global 改为 false 试试。此时根模块导入组件不会让同级的 hello 自动获得客户端。若只想让 hello 使用它，把固定参数的 ForRoot 调用从根模块移到 hello.Module 的 Imports，根模块只导入 hello.Module。若需要共享，恢复 Global 并确认 Exports 包含所注入的类型。

模块作者请直接返回 nestix.Module 字面量。需要按环境切换参数时，在工厂里判断，避免用条件分支拼装模块。当前示例只注册一个客户端，不支持靠重复调用区分同类型的多个实例。
