# 应用配置（Configuration）

用户和订单两个接口要使用同一句问候语。你只需定义一个 Config，在根模块注册一次，两边的服务就能直接读取 Config.Greeting.Prefix。每个应用启动时加载一次，同一应用内共享同一个指针，请把它当作只读数据。

[完整示例](../../examples/14-app-config/README.md) · [接入已有项目](#接入已有项目)

## 创建练习项目

已有支持 `ForRoot` 的配套 CLI 时，在空目录执行以下命令。

~~~sh
nestix new shop
cd shop
~~~

跟随仓库源码练习时，改用下面这一组命令。它会在独立目录安装与源码匹配的 CLI 并创建同名空项目。需要 Go 1.26.4+、Python 3.10+ 和 macOS 或 Linux。在仓库根目录执行，忽略脚本打印的用户模块练习。

~~~sh
TRY_DIR="$HOME/nestix-config-demo" sh scripts/try.sh
cd "$HOME/nestix-config-demo/shop"
. ../activate
~~~

两条路径任选其一。保留 go.mod、go.sum 和 nestix.yaml。下面的路径均相对于 shop，缺少的目录直接新建。若提示 undefined: appconfig.ForRoot，先检查项目和 CLI 是否来自同一份支持该 API 的源码。

## 1. 先给本地开发设置一个值

新建 `.env`，与 go.mod 放在一起。文件中只放下面这一行。

~~~dotenv
HELLO_PREFIX=Hola
~~~

把 `.env` 加入 .gitignore，团队只提交不含密钥的 .env.example。nestix.yaml 管理 CLI 选项，应用不会从它读取问候语。

## 2. 定义配置的形状

把结构体放在独立的 settings 包，业务包就能直接引用它。Greeting 是分组，叶字段 Prefix 的 env 标签指定完整变量名，不会自动拼接分组名。变量缺失时使用 Hello，显式空值会被 required 拒绝。

### 新建 `settings/config.go`

~~~go
package settings

type Config struct {
	Greeting struct {
		Prefix string `env:"HELLO_PREFIX" default:"Hello" validate:"required"`
	}
}
~~~

## 3. 只在根模块注册一次

把 appconfig.ForRoot 放在根模块的 Imports 中，与两个业务模块并列。它负责读取和校验配置。下面两个包将在接下来的步骤创建，全部文件写完再启动。

### 替换 `app.module.go`

~~~go
package main

import (
	"shop/orders"
	"shop/settings"
	"shop/users"
	"github.com/1111mp/nestix"
	"github.com/1111mp/nestix/appconfig"
)

var AppModule = nestix.Module{
	Imports: []nestix.Module{
		appconfig.ForRoot[settings.Config](),
		users.Module,
		orders.Module,
	},
}
~~~

## 4. 在用户服务读取配置

关注 Service.Config 字段。它的类型是 *settings.Config，带有 inject 空标签。这里只登记业务服务和控制器，配置已由根模块提供。

### 新建 `users/module.go`

~~~go
package users

import (
	"context"
	"shop/settings"
	"github.com/1111mp/nestix"
)

var Module = nestix.Module{
	Providers:   []any{Service{}},
	Controllers: []any{Controller{}},
}

type Service struct {
	Config *settings.Config `inject:""`
}

func (s *Service) Greet(name string) string {
	return s.Config.Greeting.Prefix + ", " + name + "! (users)"
}

// @Controller /users
type Controller struct {
	Service *Service `inject:""`
}

type Input struct {
	Name string `uri:"name" binding:"required"`
}

// @GET /:name
func (c *Controller) Hello(_ context.Context, in Input) (string, error) {
	return c.Service.Greet(in.Name), nil
}
~~~

## 5. 在订单模块复用同一份配置

订单模块无需导入用户模块，也不用再次注册配置。两个模块分别在响应末尾标出来源，方便确认配置对两边都生效。

### 新建 `orders/module.go`

~~~go
package orders

import (
	"context"
	"shop/settings"
	"github.com/1111mp/nestix"
)

var Module = nestix.Module{
	Providers:   []any{Service{}},
	Controllers: []any{Controller{}},
}

type Service struct {
	Config *settings.Config `inject:""`
}

func (s *Service) Greet(name string) string {
	return s.Config.Greeting.Prefix + ", " + name + "! (orders)"
}

// @Controller /orders
type Controller struct {
	Service *Service `inject:""`
}

type Input struct {
	Name string `uri:"name" binding:"required"`
}

// @GET /:name
func (c *Controller) Hello(_ context.Context, in Input) (string, error) {
	return c.Service.Greet(in.Name), nil
}
~~~

## 6. 启动应用

全局前缀 /api 会加到每条路由前面。已有入口可以保留，下面给出练习项目的完整入口。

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

在项目根目录运行。保存 Go 源码后 dev 会自动热更新。未运行 dev 时，可以单独执行 `nestix generate`，它只生成代码，不启动服务。

~~~sh
nestix dev
~~~

看到 Ready 后，在另一个终端执行请求。

~~~sh
curl -i http://127.0.0.1:8080/api/users/Ada
# 200 "Hola, Ada! (users)"
curl -i http://127.0.0.1:8080/api/orders/Ada
# 200 "Hola, Ada! (orders)"
~~~

## 覆盖配置和验证失败

在第一个终端按 Ctrl+C，再执行下面的命令。重复两个请求，问候语都会变成 Hi，文件内容仍为 Hola。

~~~sh
HELLO_PREFIX=Hi nestix dev
~~~

再次停止，故意提供空值。

~~~sh
HELLO_PREFIX='' nestix dev
~~~

启动会在监听前失败，诊断包含 Greeting.Prefix 和 required。按 Ctrl+C 后去掉命令前的赋值重新启动即可恢复。修改 .env 后也要重启。删除练习用的 .env 并确保系统未设置 HELLO_PREFIX，两边会使用 Hello。

## 加载规则和文件位置

1. 默认先查系统环境。若设置了 App.SetConfigLookup，自定义函数替代系统查询。返回空字符串且存在时，仍以空字符串为准。
2. 未找到时，读取启动工作目录下的 .env。默认文件可以缺失，格式错误会阻止启动。
3. 仍未找到才使用字段 default，最后执行校验。不要把整个配置返回给客户端或写入日志。

要指定必需的文件，将根模块那一项改为 `appconfig.ForRoot[settings.Config](appconfig.WithEnvFile("config.env"))`。路径相对于启动目录，文件缺失会报错。容器只使用环境变量时可改为 `appconfig.ForRoot[settings.Config](appconfig.WithoutEnvFile())`。

## 接入已有项目

复制 settings/config.go，把导入路径中的 shop 换成自己 go.mod 第一行的模块名。根模块导入 appconfig 和 settings，向原 Imports 追加 `appconfig.ForRoot[settings.Config]()`。向已有服务复制用户服务中带有 `inject:""` 标签的 Config 字段，方法里读取 s.Config.Greeting.Prefix。保留原有控制器、模块和入口。

原有 appconfig.Load 和 Lookup 可继续使用。迁移时移除提供同一类型的旧构造函数注册，避免重复。普通服务跨模块使用仍需显式导出和导入。

---

[指南目录](README.md) · 上一篇 [请求生命周期](request-lifecycle.md) · 下一篇 [CLI 配置](configuration.md)
