# A02–A05 · 注解生成、Gin HTTP 与 Fx 模块组装

这是独立 Go 模块。在本目录运行以下命令，仓库根目录的测试不会递归进入此模块。

```sh
go run ./cmd/ginapp generate routes
go run ./cmd/ginapp generate routes --check
go test -count=1 -v ./...
go test -race -count=1 ./...
go vet ./...
```

编辑 internal/users/handler.go 中的路径后先执行 --check，预期退出码为 1 且原件不变。重新生成后查看 internal/users/routes_gen.go。删除 Get 和 List 时同时清理不再使用的 import，生成器会保留空 Spec。测试在临时目录启动真实 CLI，涵盖初次生成、只改注释、删除最后一个方法、重复生成、错误退出与产物保护。

## 启动示例

在本目录执行 `go run ./cmd/demo`，默认监听 `127.0.0.1:8080`。另开终端请求以下地址。

```sh
curl -i http://127.0.0.1:8080/users/u1
curl -i http://127.0.0.1:8080/users/missing
curl -i http://127.0.0.1:8080/catalog
```

预期依次为 200 和 `{"id":"u1"}`、404 和错误码 `USER_NOT_FOUND`、200 和 `["book"]`。错误体的 request_id 与 X-Request-ID 响应头一致。按 Ctrl+C 停止示例。

入口在 cmd/demo/main.go 中把 users、catalog 和 orders 显式传给 `shop.Build`，每个模块接入一次。组装层内部调用 `server.Build`，该底层函数的第一个参数供手写 Gin 路由使用，每条需提供方法、路径、来源和处理函数。Build 只挂载显式传入的模块，在监听前返回冲突双方的位置。Gin 拒绝注册时丢弃该引擎，使用独立路由树逐对定位冲突。成功构建后由调用方决定何时监听。

`go test -count=1 -v ./generate -run TestR03R04R06R07HTTP` 在临时副本中从原始示例生成并编译，使用真实回环 HTTP 请求，依次验证带前缀、无前缀、改前缀、删除最后一个方法及跨模块冲突。此回归测试依赖仓库示例的原始声明，手动改示例时请在副本中操作。

## 工作边界

- 按当前构建条件发现 internal 下声明 Module 结构体且具有 h Controller 字段的包。测试和生成文件不参与指令解析。生成文件由首行专属标记识别。整个模块被移除但留下生成文件时停止并提示人工核查。
- generate/run.go 使用内存覆盖隐藏旧文件，先提供空 Spec，再检查整批新代码和项目内非测试包。通过后逐文件临时写入再重命名。校验失败不发布。文件系统故障或并发写入时不保证跨文件事务。
- generate/scan.go 和 types.go 检查指令、同包冲突、签名和 DTO。JSON 静态检查限常见类型，动态值、循环引用和自定义编码仍需运行期处理。
- route.Of 存储已绑定的方法、输入工厂和来源。Spec 返回路由表，类型和导入路径仅供原型使用。探针和热重载留待后续。改注释后需重新生成并重启。

## Query 与 POST

```sh
curl -i 'http://127.0.0.1:8080/users?limit=5'
curl -i 'http://127.0.0.1:8080/users?limit=101'
curl -i http://127.0.0.1:8080/orders -H 'Content-Type: application/json' -d '{"user_id":"u1","quantity":2}'
curl -i http://127.0.0.1:8080/orders -H 'Content-Type: application/json' -d '{"user_id":"u1","quantity":0}'
```

预期依次为 200、400、201、400。示例只有 u1，订单保存在内存中，重启后清空。仓储冲突通过测试替身模拟。

- GET 的 form 标签只读取已声明的查询参数，重复值或转换失败返回 400。List 方法将未传和 0 视为 20，使用 *int 可区分两者。
- POST 有 json 字段时要求 application/json，可带 charset，否则返回 415。正文必须是单个对象，字段名精确匹配，拒绝重复、未知、非指针 null 和路径字段。GET 和 POST 的 uri 字段只取路径值。
- 各来源解码后统一执行一次 Gin binding 校验。校验失败返回 400 INVALID_ARGUMENT，fields 使用外部字段名。成功默认 200，POST 可显式声明 201。
- 只有 route.Error 的公开状态和错误码会传给客户端。未知错误、编码失败或 panic 返回 500 INTERNAL。手写路由可用 server.JSON 和 server.Fail。已提交响应只记日志。默认访问日志仅记录请求 ID 和状态，正文大小限制由部署侧配置。
- TestR01R08SecondPost 在临时副本中新增第二个 POST，显式重新生成和编译后请求两个接口。TestR09List、TestR10IsolatedSources、TestT02Orders、TestT07Recovery 覆盖真实 HTTP、调用次数及脱敏。

## A05 · Fx 组装实验

在 Go 1.27.5、darwin/arm64、Fx v1.24.0 下对照 `3e5398a`。入口只列出本应用需要的模块。每次 Build 创建独立的容器和路由表。users 只向容器的其他模块提供 users.Lookup，orders 的仓储、服务与 Controller 都在模块内解析。newOrderService 将提供方和消费方的接口交给 Go 编译器检查。缺少提供方时，Fx 在构建阶段报告错误。

```go
app, err := shop.Build("127.0.0.1:8080", shop.Users(), shop.Catalog(), shop.Orders())
```

| 对比项 | 原显式组装 | Fx 组装 |
|---|---|---|
| 入口组装 | 3 条语句，先建 users，再传 Lookup 和仓储，最后挂载 | 1 条语句，新增订单只需在已有列表加 shop.Orders()，模块定义另写 |
| 样板成本 | cmd/demo/main.go 共 23 行 | 入口仍为 23 行，增加信号处理。internal/shop 新增模块定义 45 行、应用及生命周期 109 行，均含空行和注释 |
| 依赖声明 | 入口显式传 u.Lookup()，可传入未挂载实例 | users 导出 Lookup，订单适配函数再声明一次所需类型，无额外 Imports 名单。每个路由模块仍需一处 mount |
| 诊断 | 构造参数类型错误由编译器报告，重复路由由 Gin 适配层定位 | 重名先报两个位置，Fx 报缺失类型、构造函数和文件行号，环按类型展开。原始错误较长，路由冲突保留双方位置 |
| 测试替身 | 直接向 NewService 或 NewModule 传接口 | 业务测试写法不变，业务层新增 Fx 类型为 0。整应用测试需提供 users.Lookup 替身模块 |

运行 `go test -count=1 -v ./internal/shop` 可查看 T04 原始诊断，以下为关键片段。

- T03 并行启动独立测试服务。相同 POST 在不同查询替身下得到 201 和 404，两份成功响应的首个订单 ID 均为 1。
- T04 依赖链为 `*orders.Module → orders.Creator → missing type: users.Lookup`。重名为 `duplicate module "users" at indices 1 and 2`（下标从 0 开始，首项是测试观察模块）。循环为 `cycle detected in dependency graph`，列出 alpha 和 beta 的构造函数。三者均未启动钩子。
- T05 按 C、B、A 注册，实际依次启动 A、B、C，C 失败后关闭 B、A 各一次。errors.Is 能分别匹配 C 启动和 B 关闭的错误。端口占用也会触发回滚。
- TestRun 通过真实回环端口验证订单创建和用户不存在，再取消上下文。TestCancelDuringStart 验证启动期间取消也会执行清理。

### 生命周期与限制

Build 不监听，构造函数需保持无资源副作用。Handler 适合无需启动资源的测试。每个 App 只运行一次。Run 在业务钩子之后监听，退出时先排空 HTTP，再逆序停止依赖。启动和关闭各有独立的 Fx 超时时间，启动期间的取消在 Start 返回后处理。耗尽启动超时或钩子不响应上下文时，不能保证回滚全部完成。

本轮只验证显式模块和按类型注入。Fx 按需构造，未使用的提供方可能不会被解析。未实现通用 Export 来源实例核验、就绪探针，也未比较 R1、GoNest 或 Huma 的实际代码量。internal/shop 仅供示例验证，公共 API 尚未确定。
