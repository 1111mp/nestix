# 用 Pipe 转换和校验请求参数

用户提交了 `"  Ada  "`，希望控制器收到 `"Ada"`。如果提交的全是空格，应该返回 400。可以让 Pipe 先去掉空格，再让已有的 `binding:"required"` 标签检查结果。

## 接入已有项目

将下面的声明放在订单模块的控制器包中，按项目调整包名。在该模块的 `Controllers` 中加入 `Orders{}`，用与框架版本配套的 CLI 重新生成并启动应用。

```go
package orders

import (
    "context"
    "strings"

    "github.com/1111mp/nestix/route"
)

type CreateInput struct {
    Name string `json:"name" binding:"required"`
}

type TrimName struct{}

func (*TrimName) Transform(_ context.Context, input any, _ route.ArgumentMetadata) error {
    if in, ok := input.(*CreateInput); ok {
        in.Name = strings.TrimSpace(in.Name)
    }
    return nil
}

// @Controller /orders
type Orders struct{}

// @POST /
// @UsePipes TrimName
func (*Orders) Create(_ context.Context, in CreateInput) (string, error) {
    return in.Name, nil
}
```

向 `POST /orders/` 发送 JSON 请求，保留末尾的斜杠。如有全局前缀，请加在路径前。设置 `Content-Type: application/json`。

| 请求体 | 默认结果 |
| --- | --- |
| `{"name":"  Ada  "}` | 200，响应体为 `"Ada"` |
| `{"name":"   "}` | 400，响应体为 `{"code":"INVALID_ARGUMENT"}`，控制器不会执行 |
| `{"name":42}` | 400，JSON 无法绑定到字符串，Pipe 不会执行 |

## 执行顺序与作用域

[Guard](guards.md) 放行后进入[拦截器](interceptors.md)。在最内层的 `next()` 中，框架先[绑定](binding.md) JSON、查询和路径参数，再依次执行以下 Pipe。

1. 全局。把 `nestix.GlobalPipe(Normalize{})` 或 `nestix.GlobalPipe(NewNormalize)` 放进模块的 `Providers`。依赖在声明模块中解析。
2. 控制器。把 `// @UsePipes Normalize` 写在 `@Controller` 所在的注释组中，作用于所有方法。
3. 方法。把 `// @UsePipes TrimName, CheckName` 写在对应的 HTTP 注释组中，按书写顺序执行。

三层逐层追加。全部通过后，框架按缓存计划执行标签校验，再调用顶层 DTO 的 `Validate() error`（如有），最后将 DTO 值传入控制器。无标签规则时跳过标签校验。Guard 拒绝或拦截器未调用 `next()` 时，绑定、Pipe、标签校验和自定义 Validate 都会跳过。没有配置 Pipe 的项目沿用原有绑定和校验流程。

同包的局部 Pipe 可自动构造，支持通过 `inject:""` 字段注入宿主模块可见的依赖。也可以注册工厂。跨包引用如 `@UsePipes shared.Normalize` 使用当前文件的 Go 导入名。未注册的公开非泛型结构体可自动构造。也可以使用[本地类型别名](guards.md#跨包组件)。仅在注释里使用包名无法满足 Go 对导入的使用要求。

## 输入、并发与错误

每个请求有一个独立的 DTO 指针。所有 Pipe 接收同一指针并原地修改，`metadata.Metatype` 是去掉指针后的 `reflect.Type`。首版不支持字段级 Pipe。若需自行解析数字格式，请先用字符串字段接收原值，转换后写入另一个字段。直接绑定到整数时，非法数字会在 Pipe 之前失败。

同一个 Pipe 实例会被并发请求共享。将请求数据保存在局部变量中，不要把 DTO 指针、用户身份或上下文存入实例字段。共享可变状态需要同步保护。全局 Pipe 应检查输入类型，跳过不适用的 DTO。可用 `route.ExecutionFrom(ctx)` 读取当前目标，向下游传递 `ctx` 以保留 Guard 身份和取消信号。

返回错误会跳过后续 Pipe、标签校验、自定义 Validate 和控制器。要向客户端说明输入问题，可返回 `&route.Error{Status: 400, Code: "BAD_ID"}`。错误经拦截器向外返回，最终未处理的错误进入[异常过滤器](filters.md)。普通错误默认返回 500 和 `INTERNAL`。有 Filter 时，未恢复的 panic 以 `route.PanicError{}` 交给 Filter，原始内容不会作为错误消息返回。

手写 `route.Route.Pipes` 中的空接口或带类型的空指针会使应用在监听前启动失败，错误会指出 HTTP 方法和路径。

## 独立示例 · [22-pipes](../../examples/22-pipes/README.md)

绑定 JSON 后，Trim 去掉首尾空格。把名字改成纯空格，required 校验会返回 400 和 INVALID_ARGUMENT。

在仓库根目录执行 `cd examples/22-pipes && nestix dev` 可直接预览。要自己修改代码，在工作目录中执行以下命令，将下方完整代码保存为项目的 main.go，替换默认入口。

```sh
go install github.com/1111mp/nestix/cmd/nestix@v0.3.0
nestix new demo22
cd demo22
```

```go
package main

import (
	"context"
	"log"
	"strings"

	"github.com/1111mp/nestix"
	"github.com/1111mp/nestix/route"
)

type Input struct {
	Name string `json:"name" binding:"required"`
}
type Trim struct{}

func (*Trim) Transform(_ context.Context, v any, _ route.ArgumentMetadata) error {
	if in, ok := v.(*Input); ok {
		in.Name = strings.TrimSpace(in.Name)
	}
	return nil
}

// @Controller /demo
type Controller struct{}

// @POST /check
// @UsePipes Trim
func (*Controller) Check(_ context.Context, in Input) (string, error) { return in.Name, nil }

var DemoModule = nestix.Module{Controllers: []any{Controller{}}}

func main() {
	if err := nestix.New(DemoModule).Listen(":8080"); err != nil {
		log.Fatal(err)
	}
}
```

运行 `nestix dev`，另开终端验证。

```sh
curl -i -H 'Content-Type: application/json' -d '{"name":" Ada "}' http://localhost:8080/demo/check
```

预期状态码为 200，JSON 正文为 `"Ada"`。运行中的 `nestix dev` 会在保存后自动重新生成并热更新。未启动开发服务时，可单独执行 `nestix generate`。
