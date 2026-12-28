# 控制器

把 GET 请求交给一个方法，读取路径参数。本章使用[示例 02](../../examples/02-controller/README.md)。下面的文件都已包含在项目中。

## 1. 声明接口

控制器把一组相关的请求放在一起。@Controller /hello 是公共路径，@GET /:name 声明方法和剩余路径。冒号表示这里接收一个值。请求 /api/hello/Ada 时，uri 标签把 Ada 填入 Name。字段必须导出，标签中的名字必须和路径一致。

[controller.go](../../examples/02-controller/controller.go)

~~~go
package main

import "context"

// @Controller /hello
type Controller struct{}
type input struct {
	Name string `uri:"name" binding:"required"`
}

// @GET /:name
func (c *Controller) Hello(_ context.Context, in input) (string, error) {
	return "Hello, " + in.Name + "!", nil
}
~~~

## 2. 注册控制器

将 Controller{} 加入根模块的 Controllers。如果缺少这一步，即使方法上写了注解也不会注册接口。

[app.module.go](../../examples/02-controller/app.module.go)

~~~go
package main

import "github.com/1111mp/nestix"

var AppModule = nestix.Module{
	Controllers: []any{Controller{}},
}
~~~

## 3. 设置公共前缀

SetGlobalPrefix 让所有接口共用 /api。不要在控制器路径里重复添加它。Listen 启动服务，方法返回的字符串会被编码成 JSON。

[main.go](../../examples/02-controller/main.go)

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

按[示例说明](../../examples/README.md)准备环境，在仓库根目录启动，看到 Ready 后另开终端发请求。

~~~sh
python3 examples/run.py 02-controller
~~~

~~~sh
curl -i http://127.0.0.1:8080/api/hello/Ada
# 200 "Hello, Ada!"
~~~

## 动手改一次

把 @GET /:name 改为 @GET /guest/:name。旧地址返回 404，新地址 /api/hello/guest/Ada 返回问候语。

修改终端显示的临时副本，dev 会在保存后自动热更新。退出后副本会删除。未运行 dev 时，在[持久副本](../../examples/README.md#本地预览--local-preview)中可单独运行 `nestix generate`。

---

[指南目录](README.md) · 上一篇 [第一步](first-steps.md) · 下一篇 [服务与 Provider](providers.md)
