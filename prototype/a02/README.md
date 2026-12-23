# A02–A04 · 注解生成、Gin 自动注册与 HTTP 输入输出

这是独立 Go 模块。在本目录运行以下命令，仓库根目录的测试不会递归进入此模块。

```sh
go run ./cmd/ginapp generate routes
go run ./cmd/ginapp generate routes --check
go test -count=1 -v ./...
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

入口在 cmd/demo/main.go 中把 users、catalog 和 orders 传给 `server.Build`，每个模块接入一次。第一个参数供手写 Gin 路由使用，每条需提供方法、路径、来源和处理函数。Build 只挂载显式传入的模块，在监听前返回冲突双方的位置。Gin 拒绝注册时丢弃该引擎，使用独立路由树逐对定位冲突。成功构建后由调用方决定何时监听。

`go test -count=1 -v ./generate -run TestR03R04R06R07HTTP` 在临时副本中从原始示例生成并编译，使用真实回环 HTTP 请求，依次验证带前缀、无前缀、改前缀、删除最后一个方法及跨模块冲突。此回归测试依赖仓库示例的原始声明，手动改示例时请在副本中操作。

## 工作边界

- 按当前构建条件发现 internal 下声明 Module 结构体且具有 h Controller 字段的包。测试和生成文件不参与指令解析。生成文件由首行专属标记识别。整个模块被移除但留下生成文件时停止并提示人工核查。
- generate/run.go 使用内存覆盖隐藏旧文件，先提供空 Spec，再检查整批新代码和项目内非测试包。通过后逐文件临时写入再重命名。校验失败不发布。文件系统故障或并发写入时不保证跨文件事务。
- generate/scan.go 和 types.go 检查指令、同包冲突、签名和 DTO。JSON 静态检查限常见类型，动态值、循环引用和自定义编码仍需运行期处理。
- route.Of 存储已绑定的方法、输入工厂和来源。Spec 返回路由表，类型和导入路径仅供原型使用。Fx 生命周期、探针和热重载留待后续。改注释后需重新生成并重启。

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
