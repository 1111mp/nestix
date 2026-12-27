# shop · 跨模块查询用户

沿用 06 的接口导出，把 users 和 orders 都接入根模块。orders 仍需直接导入 users 才能使用 Lookup。

这是独立 Go 模块 `shop.test/store`。示例只有内存用户 u1。订单接口通过用户查询接口返回用户，演示依赖如何跨模块传递，不存储订单。

## 运行示例副本

按[示例索引](../README.md)准备预览 CLI，在已激活的终端进入 `~/nestix-examples`。另开终端执行下方请求，按 Ctrl+C 停止。

~~~sh
cd examples/08-shop
nestix dev
~~~

## 试用按模块分包（v0.1.2 起）

使用当前源码构建的预览 CLI 或已对齐版本的 v0.1.2 及以上项目。在示例副本的 `nestix.yaml` 保留原有 `cliVersion` 并追加以下内容。

~~~yaml
generate:
  layout: modular
~~~

直接运行 `nestix dev`，分别访问下方 users 和 orders 接口。两个模块共享同一个用户服务，生成的装配代码分属不同 Go 包。把 `modular` 改为 `single` 并保存，热更新后再请求两个接口，响应应保持一致。

## 在新项目中接入两个模块（可选）

从框架仓库根目录打开新终端，按[上手指南](../../docs/guides/getting-started.md)准备 macOS 或 Linux 环境。下面在全新目录中创建带版本的项目，再复制示例源码。若创建失败请停止，换一个不存在的目标目录。不要在已有业务项目中覆盖文件。

~~~sh
repo="$PWD"
preview="$HOME/nestix-shop-demo"
make try TRY_DIR="$preview" &&
cd "$preview/shop" &&
. ../activate &&
go mod edit -module=shop.test/store &&
cp "$repo/examples/08-shop/app.module.go" . &&
cp -R "$repo/examples/08-shop/internal" . &&
nestix dev
~~~

`make try` 已生成与示例相同的 main.go，并为本次源码快照准备 CLI、go.mod 和 go.sum。v0.1.0 发布前请使用本地安装。另开终端验证以下请求。

~~~sh
curl -i http://127.0.0.1:8080/api/users/u1       # 200 {"id":"u1"}
curl -i http://127.0.0.1:8080/api/orders/u1      # 200 {"id":"u1"}
curl -i http://127.0.0.1:8080/api/users/missing  # 404 {"code":"USER_NOT_FOUND"}
curl -i http://127.0.0.1:8080/orders/u1          # 404，缺少 /api
~~~

在第一个终端按 Ctrl+C 停止。以后在新终端运行以下命令即可修改源码并观察热更新。需要轮询时先停止 dev，再执行 `nestix dev --watch=poll`。

~~~sh
cd "$HOME/nestix-shop-demo/shop"
. ../activate
nestix dev
~~~

## 从请求追到实现

1. [main.go](main.go) 设置全局前缀 /api。[根模块](app.module.go) 显式接入 users 和 orders。
2. [orders 控制器](internal/orders/controller.go) 在 `@Controller /orders` 下声明 `@GET /:id`，将路径参数传给 `c.Users.Get`。字段 `Users users.Lookup` 带有 `inject:""`。
3. [orders 模块](internal/orders/module.go) 直接导入 users.Module。[users 模块](internal/users/module.go) 通过 `nestix.Export[Lookup]()` 导出接口。[users.Service](internal/users/service.go) 由 `@Provider` 发现，指针实现该接口。
4. [users 控制器](internal/users/controller.go) 将 ErrNotFound 转成 404。orders 直接返回查询结果，没有这层映射。单测分别见 [users](internal/users/controller_test.go) 和 [orders](internal/orders/controller_test.go)。

需要自动验收时，在框架根目录执行 `GOWORK=off go mod download` 和 `make shop`。脚本会比对脚手架、运行三种注册方式和独立产物的 HTTP 测试。更多内容见[调试与诊断](../../docs/guides/getting-started.md#常见诊断)。

## 动手验证

在示例副本中，将 orders 控制器的 `Users users.Lookup` 改为 `Users *users.Service`。任选一种方式验证，完成后恢复原代码并保存。

- **热更新**　保持 `nestix dev` 运行，保存修改。终端会提示找不到可见实现，因为 users 只导出了 Lookup 接口。若旧服务仍在运行，请求仍会返回旧结果。
- **只检查装配**　未运行 dev 时，在副本根目录执行 `nestix generate`，复查模块可见性诊断。修复后可运行 `nestix test` 验证。
