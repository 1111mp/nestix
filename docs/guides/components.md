# 控制器、Provider 与模块

假设问候接口需要给姓名加上称谓。谁来读 URL，谁来决定称谓，谁负责把两者接起来？下面沿用[示例 06](../../examples/06-multi-module/README.md)，所有代码都已包含在示例中。

## 先请求一次

按[示例索引](../../examples/README.md)准备本地预览环境，在已激活的预览根目录执行以下命令。

~~~sh
cd examples/06-multi-module
nestix dev
~~~

另开终端执行以下命令。预期返回 HTTP 200 和 JSON 字符串 `"Hello, Dr. Ada!"`。

~~~sh
curl -i http://127.0.0.1:8080/api/hello/Ada
~~~

## 控制器怎样拿到 Ada

[入口](../../examples/06-multi-module/main.go)设置了全局前缀 `/api`。[控制器](../../examples/06-multi-module/internal/greetings/controller.go)补上 `/hello`，方法再补上 `/:name`。路径中的 Ada 通过 `uri:"name"` 填入输入结构体。

~~~go
// @Controller /hello
type Controller struct {
    Names names.Formatter `inject:""`
}

type input struct {
    Name string `uri:"name" binding:"required"`
}

// @GET /:name
func (c *Controller) Hello(_ context.Context, in input) (string, error) {
    return "Hello, " + c.Names.Format(in.Name) + "!", nil
}
~~~

## Provider 怎样决定称谓

打开 [internal/names/module.go](../../examples/06-multi-module/internal/names/module.go)。控制器依赖 Formatter 接口，Service 实现它。和 [NestJS Providers](https://docs.nestjs.com/providers) 一样，控制器可以把业务规则交给可替换的服务。这里用 Go 接口和字段标签声明依赖。

~~~go
type Formatter interface{ Format(string) string }

// @Provider
type Service struct{}

func (*Service) Format(name string) string { return "Dr. " + name }
~~~

在预览副本中把 `"Dr. "` 改为 `"Prof. "`，保存后等待 `nestix dev` 自动热更新。再次请求应得到 `"Hello, Prof. Ada!"`。未运行 dev 时可单独执行 `nestix generate` 检查装配，再启动服务验证响应。

[控制器单测](../../examples/06-multi-module/internal/greetings/controller_test.go)仍然会通过，因为测试注入了自己的 fakeNames。想验证真实称谓规则，请对 Service 写单测，或请求上面的 HTTP 接口。

## 两个模块怎样连接

在 names 中，`@Discover` 发现本包的 Service，Exports 让其他模块能使用 Formatter。

~~~go
// @Discover
var Module = nestix.Module{Exports: []any{nestix.Export[Formatter]()}}
~~~

在 [greetings](../../examples/06-multi-module/internal/greetings/module.go) 中，Imports 声明对 names 的直接依赖。

~~~go
// @Discover
var Module = nestix.Module{Imports: []nestix.Module{names.Module}}
~~~

[根模块](../../examples/06-multi-module/app.module.go)只需导入 greetings。若无法解析 Formatter，依次检查 Service 是否实现接口、names 是否导出接口、greetings 是否直接导入 names。仅在根模块同时导入两者不会建立这条依赖。

---

[指南目录](README.md) · 上一篇 [依赖注入](dependency-injection.md) · 下一篇 [Provider 初始化错误](provider-errors.md)
