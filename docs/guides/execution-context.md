# 执行上下文与角色授权

升级时同步更新 Nestix 依赖和 CLI，重启 `nestix dev` 自动热更新，未运行时执行 `nestix generate`。

## 读取当前请求

在 Guard、Interceptor、Controller 或 Filter 中调用 `exec, ok := route.ExecutionFrom(ctx)`。进入路由前（例如中间件中）可能得到 `ok == false`。Guard 放行时应返回原上下文或它的子上下文，以保留取消信号、截止时间和请求数据。

- `exec.Type()` 返回 `"http"`，`exec.Pattern()` 返回匹配到的路径模板，例如 `/orders/:id`。
- `exec.Controller()` 用 Go 类型区分控制器，`exec.Handler()` 还包含方法名。`route.Controller[Orders]()` 与 `route.Controller[*Orders]()` 相等。
- `exec.Request()` 每次返回独立的 HTTP 请求快照，保留方法、URL、请求头、Host、远端地址、请求 URI、协议和路径模板。数据在中间件之后、第一个 Guard 之前捕获，`Context()` 使用调用 `ExecutionFrom` 时的上下文。修改快照不会影响绑定或后续读取。请求体为 `http.NoBody`，没有 `GetBody` 或响应写入接口。请求头可能含凭据，请勿整份记录。

**旧生成代码仍可编译运行。** 旧版 `route.Of` 未记录目标，此时 `ok` 可以为真，但 `exec.HasHandler()` 为假。依赖目标的授权应拒绝请求并检查 CLI 版本。重新生成后两种布局都会写入目标。开发模式会丢弃旧格式的生成快照。

## 用 Guard 读取策略

在声明 `Orders` 控制器的包中定义以下策略。将 `Policy` 放入模块的 `Providers: []any{Policy}`，并在控制器上添加 `// @UseGuards AuthGuard, RoleGuard`。前置 AuthGuard 应验证身份，再通过 `context.WithValue(ctx, roleKey{}, role)` 传递可信角色。不要直接相信客户端传入的角色。

```go
import (
    "context"
    "net/http"
    "slices"

    "github.com/1111mp/nestix/route"
)

var roles = route.ListKey[string]("roles")

type roleKey struct{}

func Policy() (*route.Reflector, error) {
    orders := route.Controller[Orders]()
    return route.NewReflector(
        roles.On(orders, []string{"admin"}),
        roles.On(orders.Handler("List"), []string{"staff", "admin"}),
    )
}

type RoleGuard struct {
    Policy *route.Reflector `inject:""`
}

func (g *RoleGuard) CanActivate(ctx context.Context, _ http.Header) (context.Context, error) {
    denied := &route.Error{Status: http.StatusForbidden, Code: "FORBIDDEN"}
    exec, ok := route.ExecutionFrom(ctx)
    if !ok || !exec.HasHandler() {
        return nil, denied
    }
    allowed, defined := roles.GetAllAndOverride(g.Policy, exec.Handler(), exec.Controller())
    role, authenticated := ctx.Value(roleKey{}).(string)
    if !authenticated || !defined || !slices.Contains(allowed, role) {
        return nil, denied
    }
    return ctx, nil
}
```

这里 `List` 允许 staff 或 admin，其他方法要求 admin。此策略拒绝空列表。若业务允许公开访问，应显式声明并检查公开策略，不能把缺失目标或缺失值解释为公开。

构造 Reflector 时，同一目标重复声明同一键、空方法名或不存在的导出方法都会返回错误。请将错误交给 Provider 初始化流程。检查只验证 Go 方法存在，无法判断它是否注册为路由，或选中的另一个有效方法是否符合业务意图。请为每个权限边界保留 HTTP 测试。

## 键与合并规则

每次构造都创建独立的键，名称只用于诊断。声明和读取必须复用同一个键或它的副本。值限于字符串、布尔、整数、浮点数及对应的命名类型、这些标量的列表和字符串到标量的 map。暂不支持嵌套容器。声明和读取都会复制容器，构造完成的 Reflector 可并发共享。

| 调用 | 按传入目标顺序的行为 |
| --- | --- |
| `key.Get(r, target)` | 返回值及是否已定义 |
| `key.GetAll(r, targets...)` | 每个目标对应一个结果，缺失位置保留，检查 `Defined` |
| `key.GetAllAndOverride(r, targets...)` | 取首个已定义值，包括 false、零、空列表和显式 nil 容器 |
| `key.GetAllAndMerge(r, targets...)` | 跳过缺失目标。ScalarKey 收集为列表，ListKey 顺序拼接并保留重复项，ObjectKey 的同名项以后者为准 |

例如布尔键合并一个显式 false 得到 `[]bool{false}, true`。所有目标都缺失或未传目标时，合并返回结果类型的零值和 `false`，即 `nil, false`。显式声明 nil 列表则可得到 `nil, true`。

[双布局授权测试应用](../../internal/compiler/testdata/authorization/orders/module.go) 展示了模块注入、方法覆盖和异常处理。测试用请求头模拟身份，仅用于测试。

## 独立示例 · [19-execution-context](../../examples/19-execution-context/README.md)

读取请求头中的追踪编号。修改请求头再试一次，观察返回值变化。追踪编号只用于关联日志，不能作为身份证明。

在仓库根目录执行 `python3 examples/run.py 19-execution-context` 可直接预览。要自己修改代码，在工作目录中执行以下命令，将下方完整代码保存为项目的 main.go，替换默认入口。

```sh
go install github.com/1111mp/nestix/cmd/nestix@v0.3.0
nestix new demo19
cd demo19
```

```go
package main

import (
	"context"
	"log"

	"github.com/1111mp/nestix"
	"github.com/1111mp/nestix/route"
)

// @Controller /demo
type Controller struct{}

// @GET /check
func (*Controller) Check(ctx context.Context, _ struct{}) (string, error) {
	ex, ok := route.ExecutionFrom(ctx)
	if !ok {
		return "", &route.Error{Status: 500, Code: "NO_CONTEXT"}
	}
	return ex.Request().Header.Get("X-Trace"), nil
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
curl -i -H "X-Trace: abc" http://localhost:8080/demo/check
```

预期状态码为 200，JSON 正文为 `"abc"`。运行中的 `nestix dev` 会在保存后自动重新生成并热更新。未启动开发服务时，可单独执行 `nestix generate`。
