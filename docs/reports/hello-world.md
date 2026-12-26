# Hello World 依赖与启动基线

> 历史测试记录。文中的框架名称与路径已统一为 Nestix，测试数据保留原值。

2026-12-25，macOS arm64，Go 1.27.5。对象为[示例 01](../../examples/01-hello-world/README.md) 显式注册版本，框架源码基于 afeee1d。结果仅代表本机与当前依赖版本。

## 为什么有 34 行 indirect

业务源码直接引用 Nestix。生成代码还会引用同一模块的 route 包。独立示例执行 `go mod tidy -diff` 无差异。Go 整理模块时还考虑其他构建标签和测试依赖，因此未选用的 JSON 实现也会出现在 go.mod 中。保留 Gin、Fx 及其默认功能时，没有可直接删除的间接项。切换标签不会缩短 tidy 后的清单。

下表按 `go mod why -m` 的一条路径归因，省略共同的示例和框架前缀。Gin 经 HTTP 适配层引入，Fx 经运行时引入。路径不唯一，如 x/sys 也被 go-isatty 使用。BSON 编解码引入 MongoDB 模块，示例没有连接数据库。

默认构建有 23 个间接模块出现在 `go version -m` 中，另 11 个未出现。用 `go tool nm` 检索模块路径可找到其中 22 个的符号。go-isatty 在编译依赖和构建信息里，未检出独立符号，内联等优化可能影响结果。模块出现不代表整个模块都链接进产物。

| 间接模块 | 上游路径 | 构建信息 | 可见符号 |
| --- | --- | --- | --- |
| `github.com/bytedance/gopkg` | gin → gin/codec/json → bytedance/sonic → bytedance/sonic/ast | 无 | 无 |
| `github.com/bytedance/sonic` | gin → gin/codec/json | 无 | 无 |
| `github.com/bytedance/sonic/loader` | gin → gin/codec/json → bytedance/sonic → bytedance/sonic/encoder → bytedance/sonic/internal/encoder | 无 | 无 |
| `github.com/cloudwego/base64x` | gin → gin/codec/json → bytedance/sonic → bytedance/sonic/internal/rt | 无 | 无 |
| `github.com/gabriel-vasile/mimetype` | gin → gin/binding → go-playground/validator/v10 | 有 | 有 |
| `github.com/gin-contrib/sse` | gin | 有 | 有 |
| `github.com/gin-gonic/gin` | HTTP 适配层 | 有 | 有 |
| `github.com/go-playground/locales` | gin → gin/binding → go-playground/validator/v10 → go-playground/universal-translator | 有 | 有 |
| `github.com/go-playground/universal-translator` | gin → gin/binding → go-playground/validator/v10 | 有 | 有 |
| `github.com/go-playground/validator/v10` | gin → gin/binding | 有 | 有 |
| `github.com/goccy/go-json` | gin → gin/codec/json | 无 | 无 |
| `github.com/goccy/go-yaml` | gin → gin/binding | 有 | 有 |
| `github.com/json-iterator/go` | gin → gin/codec/json | 无 | 无 |
| `github.com/klauspost/cpuid/v2` | gin → gin/codec/json → bytedance/sonic → bytedance/sonic/ast → bytedance/sonic/internal/native → bytedance/sonic/internal/cpu | 无 | 无 |
| `github.com/leodido/go-urn` | gin → gin/binding → go-playground/validator/v10 | 有 | 有 |
| `github.com/mattn/go-isatty` | gin | 有 | 无 |
| `github.com/modern-go/concurrent` | gin → gin/codec/json → json-iterator/go | 无 | 无 |
| `github.com/modern-go/reflect2` | gin → gin/binding → gin/binding.test 或 json-iterator/go | 无 | 无 |
| `github.com/pelletier/go-toml/v2` | gin → gin/binding | 有 | 有 |
| `github.com/quic-go/qpack` | gin → quic-go/quic-go/http3 | 有 | 有 |
| `github.com/quic-go/quic-go` | gin | 有 | 有 |
| `github.com/twitchyliquid64/golang-asm` | gin → gin/codec/json → bytedance/sonic → bytedance/sonic/encoder → bytedance/sonic/internal/encoder → bytedance/sonic/internal/jit | 无 | 无 |
| `github.com/ugorji/go/codec` | gin → gin/binding | 有 | 有 |
| `go.mongodb.org/mongo-driver/v2` | gin → gin/binding | 有 | 有 |
| `go.uber.org/dig` | fx | 有 | 有 |
| `go.uber.org/fx` | 运行时 | 有 | 有 |
| `go.uber.org/multierr` | fx | 有 | 有 |
| `go.uber.org/zap` | fx → fx/fxevent | 有 | 有 |
| `golang.org/x/arch` | gin → gin/codec/json → bytedance/sonic → bytedance/sonic/internal/rt | 无 | 无 |
| `golang.org/x/crypto` | gin → gin/binding → go-playground/validator/v10 | 有 | 有 |
| `golang.org/x/net` | gin | 有 | 有 |
| `golang.org/x/sys` | fx | 有 | 有 |
| `golang.org/x/text` | gin → gin/binding → go-playground/validator/v10 | 有 | 有 |
| `google.golang.org/protobuf` | gin → gin/binding | 有 | 有 |

对带装配的入口执行 `go list -deps`，框架仅包含根包、route、internal/adapter/gin、internal/runtime、internal/launch。未引入 CLI、编译器、监听器、Cobra、fsnotify、fatih/color 或 x/tools。工作区解析模块图可能读取工具的 go.mod，与应用链接范围不同。

## 体积和首次请求

| 构建 | 字节 | MiB | 首次正确响应中位数 | 响应后 RSS 中位数 |
| --- | ---: | ---: | ---: | ---: |
| 默认 | 31,435,218 | 29.98 | 9.81 ms | 18.10 MiB |
| nomsgpack | 22,156,194 | 21.13 | 10.15 ms | 16.91 MiB |

两个产物均使用 -trimpath，保留调试信息。每种构建先启动一次预热，随后独立启动 10 次，设置 GIN_MODE=release。从创建进程前开始计时，连接被拒时隔约 1 ms 重试，直到读完本机 GET /api/hello/world 的 200 及正确 JSON。立即用 ps 读取该进程 RSS，随后发送 SIGINT。包含启动、调度和 HTTP 往返，不含编译和 CLI。预热轮分别为 271 ms 和 190 ms，未控制系统缓存，不能当作冷启动保证。RSS 为瞬时驻留内存，并非峰值。两组毫秒级差异不足以断言性能变化。

只需要 JSON 的应用可按需去掉 MessagePack，实测节省 8.85 MiB（29.5%）。该标签会移除 Gin 的 MessagePack 绑定和渲染 API，也影响业务依赖的构建条件，因此保留默认行为。

在[激活预览环境](../../examples/README.md)后进入 01 目录，在 POSIX shell 中复查。最后一行会覆盖默认产物，恢复时重新执行 nestix build。

~~~sh
go mod tidy -diff
go mod why -m $(awk '/indirect/{print $1}' go.mod)
nestix build
go list -mod=readonly -overlay=.nestix/generated/overlay.json -deps .
go version -m bin/01-hello-world
go tool nm bin/01-hello-world
GOFLAGS=-tags=nomsgpack nestix build
~~~

## 公共 API 评审

- 保留 `nestix.New(AppModule)` 和现有 Module 字段。01–04 显式列出组件，空结构体标记和构造函数的差异可在 03、04 直接对照。`[]any` 支持两种声明，但 Go 编译器无法检查所有元素，需运行 nestix generate 或 nestix test。
- 路由注解只描述路径。显式注册删除后，即使方法单测通过，生成的接口也会消失。CI 在副本中删除该行并重新生成，随后恢复声明并验证 HTTP。
- 05 起才使用可选的包内发现。Imports 控制模块可达性，Exports 限定依赖可见性。06 和 08 都让消费方直接导入提供方。生成代码使用的 InstallV1 和 NodeV1 不需要业务调用。
