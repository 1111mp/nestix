# A02–A06b · 注解生成、Gin HTTP、Fx 模块组装与开发模式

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
- route.Of 存储已绑定的方法、输入工厂和来源。Spec 返回路由表，类型和导入路径仅供原型使用。普通 go run ./cmd/demo 使用现有产物，改注释后需手动重新生成并重启。开发时可用下方的 ginapp dev。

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

## A06 · 保存后自动重启

在本目录启动一次，保持终端打开。已有 ginapp 二进制时可直接执行 `ginapp dev`。

```sh
go run ./cmd/ginapp dev
```

默认监听 `127.0.0.1:8080`，可用 `GINAPP_DEV_ADDR=127.0.0.1:9080` 覆盖。看到 `dev: serving v1 pid=… addr=…` 后即可请求。版本号按本次 dev 的构建尝试计数，失败也占号。路由日志列出方法、最终路径、来源和处理方法。

只在 `internal/orders/handler.go` 末尾增加以下方法并保存。模块和应用入口不用改。

```go
// @POST /more 201
func (h Controller) More(ctx context.Context, in input) (Order, error) {
    return h.Create(ctx, in)
}
```

在另一个终端请求，两个地址都应返回 201。将 /more 改成 /moved 并保存，新版就绪后 /more 返回 404。删除模块最后一个接口时同步清理无用导入，生成器会写空 Spec。

```sh
for path in orders more; do
  curl -i "http://127.0.0.1:8080/$path" -H 'Content-Type: application/json' -d '{"user_id":"u1","quantity":2}'
done
```

### A06b · 文件监听评审结论

- 默认用 fsnotify，启动输出 `watch=fsnotify`。先注册各目录再读取目录内容，建立路径和内容摘要后立即构建。空闲时无需定时扫描。新建、移入或替换目录会补扫子树并更新监听，移出时清理。编辑器原子替换按最终路径处理。
- 最后一次相关事件后等 150 ms，再核对变动文件或子树。路径和内容均相同的保存不会重试。范围为 Go 和汇编源码、根 go.mod 和 go.sum，忽略 routes_gen.go、测试文件、隐藏及下划线路径、vendor、testdata。仅改嵌入资源或模块外依赖需重新启动 dev。
- 生成和编译期间继续收事件，切换前处理已排队的通知并等防抖结束。期间已观测到不同版本就丢弃候选，即使随后又改回原文。操作系统尚未送达的事件仍可能在切换后才被处理。
- 事件溢出立即重建监听并全量核对。初始化、补注册或恢复失败会输出原因和 `falling back to watch=poll (1s)`，本次进程改为每秒扫描。轮询发现变化后每隔 150ms 复核，快照稳定后再开始构建。构建期间发现变化仍会作废本次结果，构建完成时也会复核。扫描失败报告路径，保留可用进程，恢复后继续。macOS 监听大量文件时可能触及文件描述符上限。
- 挂载目录可能静默漏报，无法从没有事件判断是否正常。可手动执行 `go run ./cmd/ginapp dev --watch=poll`，日志显示 `watch=poll (1s)`。重新启动默认命令可再次尝试事件模式。

### 故障与边界

- 串行生成、编译 ./cmd/demo，结束时若源码摘要改变则丢弃候选并处理最新内容。生成成功后产物可先于运行版本更新。生成或编译失败时 `still serving` 给出旧版本及 PID，原进程和内存数据保留。无可用版本时提示 `not listening`，继续监听源码变化。端口释放后需改动源码或重启 dev。
- 编译成功才停止原服务。新进程通过继承的管道报告监听成功。端口占用、跨模块冲突或 15 秒内未就绪会触发启动失败，若有上一版则尝试重新启动旧二进制。切换有短暂中断，内存订单清空，回退也可能失败。子进程意外退出后等待下一次源码变化。
- Ctrl+C 或 SIGTERM 会取消构建，通知示例进程退出，最多给它 5 秒排空请求，随后强制结束并回收，删除临时二进制。未覆盖父进程被强杀、Windows 或零停机切换。

### 端到端复现

```sh
go test -count=1 -v -run '^TestDevHTTP$' ./generate
go run ./cmd/ginapp generate routes --check
go test -count=1 ./...
go test -race -count=1 ./...
go vet ./...
```

TestDevHTTP 分别用默认事件模式和强制轮询在临时项目中启动 CLI 和真实 HTTP 子进程。通过占用端口验证首次监听失败，通过错误注解和缺失链接符号分别验证生成及构建失败，检查原 PID 与递增订单 ID。跨模块冲突触发旧版重启。最后检查连续保存、构建期间修改、生成空表、空闲时无重复重启、退出后 PID 消失、端口关闭及临时目录清理。

A06 旧版一次测量（Go 1.27.5，darwin/arm64，已有构建缓存），从写完文件到收到 HTTP 响应或诊断，包含防抖和编译时间，不作为性能承诺。

| 操作 | 耗时 | 结果 |
|---|---:|---|
| 追加第二个 POST | 2.33 秒 | /more 和 /orders 均返回 201 |
| 把 @POST 写成 @POTS | 0.66 秒 | internal/orders/handler.go:19，提示合法写法和仍在服务的版本 |
| 修复构建并连续保存改路径 | 2.87 秒 | /moved 返回 201，/more 返回 404 |
| 上一轮构建期间删除所有订单接口 | 3.84 秒 | 丢弃过期版本，三个订单地址均返回 404 |

### A06b · 本机对照记录

2026-12-23，darwin/arm64，Go 1.27.5。两份相同的 7b3ab22 原型副本，各有 24 个受监控文件。使用旧版和 A06b 开发版 CLI，在首次服务就绪后空闲 60 秒。临时统计监听器遍历次数和 ReadFile 成功返回的字节，CPU 另用无统计代码的 dev 父进程测量，取 ps 累计 CPU 时间差。逻辑读取量包含缓存命中，无法据此推断物理磁盘流量。

| 空闲 60 秒 | 100 ms 轮询 | fsnotify |
|---|---:|---:|
| 全量扫描 | 601 | 0 |
| 文件读取次数 | 14,424 | 0 |
| 读取字节 | 31,577,141 | 0 |
| 重新构建 | 0 | 0 |
| CPU 时间 | 1.01 秒 | 0.00 秒（显示精度 0.01 秒） |

已有 Go 构建缓存，每组依次修改订单 POST 路径 20 次。写完后计时，记录 preparing 日志、go build 起止和新路径首次 POST 返回 201 的时间。P95 取排序第 19 项。统计代码只在临时副本中使用，编译耗时已包含在端到端耗时内。

| 毫秒，中位数 / P95 | 100 ms 轮询 | fsnotify |
|---|---:|---:|
| 保存至开始生成 | 124 / 180 | 153 / 155 |
| go build | 746 / 811 | 712.5 / 775 |
| 保存至 HTTP 生效 | 2397 / 3019 | 2222 / 2830 |

保存至生成的 P95 达到 300 ms 以内的目标，中位数增加 29 ms。端到端数据受编译缓存和本机负载影响，不作加速承诺。Linux amd64 仅验证 CLI 交叉编译，未实测 Linux、Windows、网络挂载或真实内核队列溢出。

事件模式另测每隔 50 ms 保存一次共 10 次，只发布最终版本。原子替换、同内容重写、写生成文件、构建中删掉最后接口由 TestDevHTTP 覆盖。TestWatchTree 检查子目录即时写入、移入移出和改名。TestWatchRecovery 注入溢出并关闭后端模拟补注册失败，验证重建、提示和降级后仍能检测保存。手工 HTTP 验证整目录替换后新路径返回 201、旧路径返回 404，重建原目录并立即写入后结果反转。
