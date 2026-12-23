# A02 · 注解生成与 Gin 自动注册原型

这是独立 Go 模块。在本目录运行以下命令，仓库根目录的测试不会递归进入此模块。

```sh
go run ./cmd/ginapp generate routes
go run ./cmd/ginapp generate routes --check
go test -count=1 -v ./...
go vet ./...
```

编辑 internal/users/handler.go 中的路径后先执行 --check，预期退出码为 1 且原件不变。重新生成后查看 internal/users/routes_gen.go。删除 Get 时同时清理不再使用的 import，生成器会保留空 Spec。测试在临时目录启动真实 CLI，涵盖初次生成、只改注释、删除最后一个方法、重复生成、错误退出与产物保护。

## 启动示例

在本目录执行 `go run ./cmd/demo`，默认监听 `127.0.0.1:8080`。另开终端请求以下地址。

```sh
curl -i http://127.0.0.1:8080/users/u1
curl -i http://127.0.0.1:8080/users/missing
curl -i http://127.0.0.1:8080/catalog
```

预期依次为 200 和 `{"id":"u1"}`、404 和错误码 `USER_NOT_FOUND`、200 和 `["book"]`。错误体的 request_id 与 X-Request-ID 响应头一致。按 Ctrl+C 停止示例。

入口只需调用一次 `server.Build(nil, users.NewModule(), catalog.NewModule())`。第一个参数供手写 Gin 路由使用，每条需提供方法、路径、来源和处理函数。Build 只挂载显式传入的模块，在监听前返回冲突双方的位置。Gin 拒绝注册时丢弃该引擎，使用独立路由树逐对定位冲突。成功构建后由调用方决定何时监听。

`go test -count=1 -v ./generate -run TestR03R04R06R07HTTP` 在临时副本中从原始示例生成并编译，使用真实回环 HTTP 请求，依次验证带前缀、无前缀、改前缀、删除最后一个方法及跨模块冲突。此回归测试依赖仓库示例的原始声明，手动改示例时请在副本中操作。

## 工作边界

- 按当前构建条件发现 internal 下声明 Module 结构体且具有 h Controller 字段的包。测试和生成文件不参与指令解析。生成文件由首行专属标记识别。整个模块被移除但留下生成文件时停止并提示人工核查。
- generate/run.go 使用内存覆盖隐藏旧文件，先提供空 Spec，再检查整批新代码和项目内非测试包。通过后逐文件临时写入再重命名。校验失败不发布。文件系统故障或并发写入时不保证跨文件事务。
- generate/scan.go 和 types.go 检查指令、同包冲突、签名和 DTO。JSON 静态检查限常见类型，动态值、循环引用和自定义编码仍需运行期处理。
- route.Of 存储已绑定的方法、输入工厂和来源。Spec 返回路由表，类型和导入路径仅供原型使用。运行时仅接入 GET 和空输入或纯 uri 输入，使用 Gin 绑定并校验。查询参数不能覆盖路径字段。生成器可解析的 form 和 POST 在 Build 时明确报错。多来源绑定、Fx 生命周期、探针和热重载留待后续。改注释后需重新生成并重启。
