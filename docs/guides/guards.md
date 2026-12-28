# Guard 与请求身份

## 要求调用者先出示凭据

只保护一个方法时，把访问规则写在这个方法上方，读代码就能看见谁可以调用它。这里用固定的演示令牌练习成功和拒绝两条路径。实际应用要替换成自己的令牌验证逻辑，检查有效期和签发方，不能把示例令牌当作密钥。

[完整项目](../../examples/10-guards/README.md) · [接入已有项目](#接入已有项目)

## Guard 必须放进 Providers 吗？

**局部使用通常不用注册 Guard。** 在方法或控制器上写 `@UseGuards TokenGuard` 即可。框架优先使用唯一可见的 Provider，否则自动创建宿主包内公开的非泛型结构体。同一模块复用实例。跨包 Guard 必须有可见注册。

**依赖仍须可见。** 宿主模块可以自己提供依赖，也可以直接导入导出该依赖的模块，或使用全局模块的导出。缺失或仅在其他模块私有时，生成失败，开发服务无法加载这次改动。需要调用自定义构造函数时，将函数放入 Providers，框架不会根据函数名猜测构造函数。

## 创建练习项目

使用支持 Guard 自动构造的配套 CLI 和框架，在空目录执行以下命令。

~~~sh
nestix new lesson10
cd lesson10
~~~

跟随源码练习时，可改在仓库根目录执行下面这组命令，使用与当前源码一致的 CLI 和框架。需要 Go 1.26.4+、Python 3.10+ 和 macOS 或 Linux。跳过脚本打印的 users 练习。

~~~sh
TRY_DIR="$HOME/nestix-lesson10" sh scripts/try.sh
cd "$HOME/nestix-lesson10/shop"
. ../activate
~~~

下面的路径相对于这个新目录。已有文件用整段代码替换，新文件按标题创建。保留脚手架生成的 go.mod、go.sum 和 nestix.yaml。

## 实现 CanActivate

### 新建 `guard.go`

检查 Authorization 是否恰好出现一次，再比较完整值。缺失、重复或值错误都返回 401。通过时返回原来的 ctx，让下游保留请求的取消信号。若已经确认身份但没有权限，应返回 403。

~~~go
package main

import (
	"context"
	"net/http"

	"github.com/1111mp/nestix/route"
)

type TokenGuard struct{}

func (*TokenGuard) CanActivate(ctx context.Context, h http.Header) (context.Context, error) {
	if len(h.Values("Authorization")) != 1 || h.Get("Authorization") != "Bearer demo" {
		return nil, &route.Error{Status: 401, Code: "UNAUTHORIZED"}
	}
	return ctx, nil
}
~~~

## 定义接收请求的方法

### 新建 `controller.go`

把注解紧贴在 Hello 方法上方。系统先检查凭据，再读取姓名。以后添加公开方法时，保留 HTTP 注解并省去 Guard 注解即可。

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
// @UseGuards TokenGuard
func (c *Controller) Hello(_ context.Context, in Input) (string, error) {
	return "Hello, " + in.Name + "!", nil
}
~~~

## 把功能接到应用里

同包的 TokenGuard 由方法注解自动创建，无需加入 Providers。控制器放入 Controllers。入口沿用脚手架的默认配置。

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
# 401 {"code":"UNAUTHORIZED"}
curl -i -H 'Authorization: Bearer demo' http://127.0.0.1:8080/api/hello/Ada
# 200 "Hello, Ada!"
~~~

## 动手改一次

把 demo 改为 guest，应收到 401。若无凭据也能成功，先检查注解是否紧贴方法，以及保存后开发服务是否成功重启。

运行中的 `nestix dev` 会在保存源码后自动热更新。未运行 dev 时，可在项目根目录单独执行 `nestix generate` 检查生成结果，它不会启动 HTTP 服务。

## 接入已有项目

将 `guard.go` 放到业务模块所在包，按包名修改首行。直接把 `// @UseGuards TokenGuard` 放到目标方法的 HTTP 注解下方。只注册 Provider 不会保护任何接口。若整个控制器都需要认证，把这条注解移到 `@Controller` 下方，避免重复检查。

## 声明顺序

1. 先执行模块注册的全局 Guard，再执行手动实例。在入口调用 `app.UseGlobalGuards(first, second)` 传入全局实例。可多次追加，作用于所有已匹配的控制器方法，包括登录方法。全局检查无法读取后续认证才会产生的身份。
2. 控制器上的注解按书写顺序追加到全局链之后。
3. 方法上的注解继续追加。空声明是生成错误，不能重置上层约束。同一个 Guard 多次出现就执行多次。

要把示例改成全局检查，删除方法上的 Guard 注解，在 Listen 前加 `app.UseGlobalGuards(&TokenGuard{})`。登录接口也会被检查，存在公开接口时优先使用方法或控制器注解。

手动传入的实例由调用方准备全部依赖。旧入口 `app.UseGuards` 仍可用，两个入口按调用顺序追加。

## 用模块注入配置并保护所有接口

沿用上面的项目，移除方法上的 Guard 注解，保留原始 main.go，不再手动传实例。把 app.module.go 替换为以下内容。

~~~go
package main

import (
	"github.com/1111mp/nestix"
	"github.com/1111mp/nestix/appconfig"
)

type Settings struct {
	Token string `env:"DEMO_TOKEN" default:"demo"`
}

var AppModule = nestix.Module{
	Imports:     []nestix.Module{appconfig.ForRoot[Settings]()},
	Providers:   []any{nestix.GlobalGuard(TokenGuard{})},
	Controllers: []any{Controller{}},
}
~~~

将 guard.go 中的结构体和方法替换如下，保留原有包名和 import。默认值只用于练习。

~~~go
type TokenGuard struct {
	Config *Settings `inject:""`
}

func (g *TokenGuard) CanActivate(ctx context.Context, h http.Header) (context.Context, error) {
	if g.Config.Token == "" || len(h.Values("Authorization")) != 1 || h.Get("Authorization") != "Bearer "+g.Config.Token {
		return nil, &route.Error{Status: 401, Code: "UNAUTHORIZED"}
	}
	return ctx, nil
}
~~~

重启时执行 `DEMO_TOKEN=guest nestix dev`。重复前面的请求，demo 应返回 401，改用 Bearer guest 应返回 200。再删掉 GlobalGuard 所在的 Providers 行，恢复方法注解，配置仍可自动注入，但只保护该方法。模块的 Global 字段只决定导出可见性，不能开启全局认证。

## 实现与注入

- 注解按当前模块的 Provider 结果类型名解析，指针使用基础类型名。支持显式构造、自动构造和模块发现。多个请求共享 Fx 实例，请勿把身份写入实例字段。
- 跨模块使用直接导入模块导出的具名接口。例见 [CookieSessionGuard](../../examples/08-shop/internal/orders/auth/session.go)。导出接口本身须包含 Guard 方法。找不到可见名称、名称歧义、签名不符时，两种布局都会在生成阶段报告注解位置。
- 成功时返回原上下文或通过 `context.WithValue` 派生的新上下文，保留取消信号与截止时间。使用包内私有键保存身份，后续 Guard 和控制器从上下文读取。
- 首个错误会停止整条链，跳过读取请求体、绑定、校验和业务调用，进入[错误处理](errors.md)。示例对未认证返回 401，权限不足返回 403。默认情况下，panic 或返回两个 nil 时返回 500。

## 与 [NestJS Guards](https://docs.nestjs.com/guards) 对照

NestJS 在局部传入 Guard 类时会自动登记它，构造函数依赖仍须可见。Nestix 对同包结构体提供相同的免注册体验，跨包类型须显式提供。NestJS 的 APP_GUARD 对应 nestix.GlobalGuard，依赖从声明它的模块解析。

Nestix 用返回的 context 传递身份。示例 08 中仅带 Cookie 请求 `/api/orders/open` 会得到 401，携带 demo-guest 的 Bearer 则得到 403。前者要检查凭据类型，后者要检查权限。删除订单还要使用同一次登录取得的 CSRF 令牌。

返回[请求生命周期](request-lifecycle.md) · [应用开发指南](README.md)

---

[指南目录](README.md) · 上一篇 [参数绑定与校验](binding.md) · 下一篇 [拦截器](interceptors.md)
