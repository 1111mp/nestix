# 强类型元数据与 Reflector

用同一个键写入和读取策略。键名用于诊断，重新创建同名键无法读取已有值。GetAllAndOverride 按传入顺序返回首个已定义值，布尔值 false 也算已定义。做权限判断时应检查返回的存在标志，缺少策略时拒绝访问。参见[角色授权](execution-context.md)。

## 独立示例 · [20-metadata](../../examples/20-metadata/README.md)

在模块注册 Policy，注入 Reflector。先查方法，再查控制器。删除第二个 On 调用后重试，结果会变为 team。

在仓库根目录执行 `cd examples/20-metadata && nestix dev` 可直接预览。要自己修改代码，在工作目录中执行以下命令，将下方完整代码保存为项目的 main.go，替换默认入口。

```sh
go install github.com/1111mp/nestix/cmd/nestix@v0.3.0
nestix new demo20
cd demo20
```

```go
package main

import (
	"context"
	"log"

	"github.com/1111mp/nestix"
	"github.com/1111mp/nestix/route"
)

var Audience = route.ScalarKey[string]("audience")

func Policy() (*route.Reflector, error) {
	c := route.Controller[Controller]()
	return route.NewReflector(Audience.On(c, "team"), Audience.On(c.Handler("Check"), "owner"))
}

// @Controller /demo
type Controller struct {
	Policy *route.Reflector `inject:""`
}

// @GET /check
func (c *Controller) Check(ctx context.Context, _ struct{}) (string, error) {
	ex, ok := route.ExecutionFrom(ctx)
	if !ok || !ex.HasHandler() {
		return "", &route.Error{Status: 500, Code: "NO_HANDLER"}
	}
	value, _ := Audience.GetAllAndOverride(c.Policy, ex.Handler(), ex.Controller())
	return value, nil
}

var DemoModule = nestix.Module{Providers: []any{Policy}, Controllers: []any{Controller{}}}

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

预期状态码为 200，JSON 正文为 `"owner"`。运行中的 `nestix dev` 会在保存后自动重新生成并热更新。未启动开发服务时，可单独执行 `nestix generate`。
