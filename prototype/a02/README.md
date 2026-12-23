# A02a · 注解生成原型

这是独立 Go 模块。在本目录运行以下命令，仓库根目录的测试不会递归进入此模块。

```sh
go run ./cmd/ginapp generate routes
go run ./cmd/ginapp generate routes --check
go test -count=1 -v ./...
go vet ./...
```

编辑 internal/users/handler.go 中的路径后先执行 --check，预期退出码为 1 且原件不变。重新生成后查看 internal/users/routes_gen.go。删除 Get 时同时清理不再使用的 import，生成器会保留空 Spec。测试在临时目录启动真实 CLI，涵盖初次生成、只改注释、删除最后一个方法、重复生成、错误退出与产物保护。

## 工作边界

- 按当前构建条件发现 internal 下声明 Module 结构体且具有 h Controller 字段的包。测试和生成文件不参与指令解析。生成文件由首行专属标记识别。整个模块被移除但留下生成文件时停止并提示人工核查。
- generate/run.go 使用内存覆盖隐藏旧文件，先提供空 Spec，再检查整批新代码和项目内非测试包。通过后逐文件临时写入再重命名。校验失败不发布。文件系统故障或并发写入时不保证跨文件事务。
- generate/scan.go 和 types.go 检查指令、同包冲突、签名和 DTO。JSON 静态检查限常见类型，动态值、循环引用和自定义编码仍需运行期处理。
- route.Of 存储已绑定的方法、输入工厂和来源。Spec 返回路由表，类型和导入路径仅供原型使用。测试直接调用生成的方法。真实 Gin 注册、跨模块冲突、HTTP 绑定与状态码、热重载均留待后续。
