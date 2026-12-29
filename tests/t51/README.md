# T51 · 同图多实例 DI 隔离原型

在仓库根目录运行。常规测试直接编译快照，前两行用于检查生成器和快照是否一致。

```sh
go generate ./tests/t51
git diff --exit-code -- tests/t51/graph_test.go
go vet ./tests/t51
GIN_MODE=release go test -race -count=20 -timeout=90s ./tests/t51
```

基线 b6cdc0e，Go 1.27.5，macOS ARM64，Fx v1.24.0。上述检查通过，20 轮 race 包耗时 1.946 秒。每轮两种方案各 33 次请求，另有 1 次反例，共 1340 次 HTTP 请求。

## 验证路径

generate.go 调用仓库编译器生成 single 布局，把 init 中的 InstallV1 调用换成返回同一组节点的测试函数。每种方案只取一次图，A、B 并发装配和启动，C 也复用该图。未写入进程全局声明。使用 runtime.Assembly、Fx、Gin 和 httptest 的真实回环 HTTP，跳过 App.Listen、进程信号和生产监听器。

- A、B 各发 16 个带不同用户头的并发请求。检查配置、仓储、服务的指针和接口视图，以及响应中的用户和资源状态。每次请求左右消费者共享 Identity，两个 Token 各自独立，跨请求和跨应用均不复用。Token 含非零大小字段，避免空结构体地址相等。
- A 停机后，在 C 的 HTTP 启动钩子注入错误。核对错误链、已启动资源逆序回滚各一次，再请求 B 并正常关闭。正常退出顺序为 HTTP、仓储、配置，失败回滚仅有仓储、配置。生命周期由测试显式注册，仓储用原子开关模拟，未验证真实数据库及构造期间自行分配资源的清理。

## 取舍

- Fx 原生方案按生成器内部名称替换配置和仓储，并用 fx.As 单独替换 Store 视图。TestConcreteOnly 锁定反例，具体类型得到 mock-A，接口却得到 original-A。只替换具体类型可能意外调用真实构造器。参见当前依赖的 [Fx Replace 文档及实现](https://github.com/uber-go/fx/blob/v1.24.0/replace.go)。
- 建议后续优先验证实例级装配。浅拷贝节点数组，只改两个 New，沿用原输入与作用域，由 Assembly 统一派生接口视图。Inputs 等嵌套数据必须只读，工厂捕获的可变对象不会自动复制。此处替换的是单例，验证了下游请求级和瞬态消费行为，未实现任意作用域的替换。
- 两种方案都依赖这个样例的节点顺序。正式设计需解决跨模块同类型定位、签名和作用域校验、重复或缺失目标诊断。节点序号和内部名称不应成为公共 API。未覆盖 modular 布局或多入口。
