# 自定义注解与共享授权策略

业务可以把强类型元数据键声明为注解。生成器检查注释，应用启动时构建索引。注解本身不会执行授权，仍须注册 Guard。升级时同步更新 CLI 和框架依赖，重启 `nestix dev` 自动热更新，未运行时执行 `nestix generate`。

## 声明键

在业务包或项目的共享包中声明导出变量。例如在 `example.com/shop/policy` 中定义以下两个键。

```go
package policy

import "github.com/1111mp/nestix/route"

// @Decorator Roles
var AllowedRoles = route.ListKey[string]("access.roles")

// @Decorator Public
var Anonymous = route.ScalarKey[bool]("access.public")
```

- 在单个包级 `var` 声明上使用 `@Decorator Name`，名称须为 Go 导出标识符。直接调用上述构造器，不支持包装函数、分组声明或其他键类型。声明后不要重新赋值。构造器的字符串仅供诊断，Guard 必须引用原变量。
- 控制器包可使用同包及直接导入包的声明。作用域覆盖整个包，别名不改变注解名。只在注释中引用时可用空白导入。不会通过间接依赖查找。来自多个包的同名注解在引用处报错，并列出声明位置。
- 布尔注解省略参数表示 `true`，也可以显式写 `true` 或 `false`。列表参数是以逗号分隔的非空 Go 标识符，不接受引号、空项和单独的下划线。列表按原顺序保留。
- 注解须在文档注释中独占一行。普通叙述中的邮箱和行内 @ 提及不会参与解析。内置名称、重复声明、同一目标重复使用、未知名称和非法参数会在生成时报出文件与行号。

## 在控制器使用

```go
package orders

import (
    "context"
    _ "example.com/shop/policy"
)

// @Controller /orders
// @Public
// @Roles admin
type Orders struct{}

// @GET /list
// @Public false
// @Roles staff, manager
func (*Orders) List(context.Context, struct{}) (string, error) {
    return "orders", nil
}
```

把控制器加入模块，并注册全局 Guard。以下片段在 Guard 内使用，假设 `role` 来自已验证的身份，`denied` 是业务拒绝错误。Guard 所在文件应正常导入 `policy` 和 `slices`。

```go
ex, ok := route.ExecutionFrom(ctx)
if !ok || !ex.HasHandler() || ex.Reflector() == nil {
    return nil, denied
}
r := ex.Reflector()
public, _ := policy.Anonymous.GetAllAndOverride(r, ex.Handler(), ex.Controller())
if public {
    return ctx, nil
}
roles, defined := policy.AllowedRoles.GetAllAndOverride(r, ex.Handler(), ex.Controller())
if !defined || !slices.Contains(roles, role) {
    return nil, denied
}
return ctx, nil
```

方法优先时，`List` 的 `false` 覆盖控制器的公开标记，只有 staff 和 manager 可访问。注意其他未标注的方法会继承公开标记。敏感控制器建议默认拒绝，仅在允许匿名的方法上声明 `@Public`。

## 与手写元数据共存

有注解时，所有路由共享应用级索引。没有手写 Provider 时，直接使用 `ex.Reflector()`。需要字段注入时，按现有模块可见性规则注册一个返回 `*route.Reflector` 或 `(*route.Reflector, error)` 的工厂，可在工厂中调用 `route.NewReflector(entries...)` 提供额外策略。跨模块注入时显式导出并导入，或使用全局模块。

框架在依赖者构造前合并策略，注入值和请求读取的是同一实例。原工厂返回的索引保持不变。只要有生成元数据，手写策略也会通过执行上下文在应用内共享，请勿存放秘密。多个 Reflector 工厂、工厂返回 nil、同一目标同一键重复注册都会使 `Listen` 在监听前返回错误，即使两个值相同也不覆盖。

纯手写项目保留原有模块隔离与注入方式，此时 `ex.Reflector()` 返回 nil。详见[执行上下文与角色授权](execution-context.md)及[双布局测试应用](../../internal/compiler/testdata/decorators/main.go)。

## 独立示例 · [21-decorators](../../examples/21-decorators/README.md)

先用 @Decorator 声明键，再用 @Featured 标记方法。改成 @Featured false 后重试。这里仅展示标记，授权仍需 Guard。

在仓库根目录执行 `python3 examples/run.py 21-decorators` 可直接预览。要自己修改代码，在工作目录中执行以下命令，将下方完整代码保存为项目的 main.go，替换默认入口。

```sh
go install github.com/1111mp/nestix/cmd/nestix@v0.3.0
nestix new demo21
cd demo21
```

```go
package main

import (
	"context"
	"log"

	"github.com/1111mp/nestix"
	"github.com/1111mp/nestix/route"
)

// @Decorator Featured
var FeaturedKey = route.ScalarKey[bool]("featured")

// @Controller /demo
type Controller struct{}

// @GET /check
// @Featured
func (*Controller) Check(ctx context.Context, _ struct{}) (bool, error) {
	ex, ok := route.ExecutionFrom(ctx)
	if !ok || !ex.HasHandler() || ex.Reflector() == nil {
		return false, &route.Error{Status: 500, Code: "NO_POLICY"}
	}
	v, _ := FeaturedKey.GetAllAndOverride(ex.Reflector(), ex.Handler(), ex.Controller())
	return v, nil
}

var DemoModule = nestix.Module{Controllers: []any{Controller{}}}

func main() {
	if err := nestix.New(DemoModule).Listen(":8080"); err != nil {
		log.Fatal(err)
	}
}
```

运行 `nestix dev`，另开终端验证。

```sh
curl -i  http://localhost:8080/demo/check
```

预期状态码为 200，JSON 正文为 `true`。运行中的 `nestix dev` 会在保存后自动重新生成并热更新。未启动开发服务时，可单独执行 `nestix generate`。
