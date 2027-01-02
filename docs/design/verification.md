# 验证方法

本文件说明修改请求链、生成图、生命周期和性能热点时的验证方式。行为约束见 [请求契约](request-contract.md)，具体用例以源码中的测试为准。

## 按变更选择验证范围

| 变更 | 需要验证的行为 |
| --- | --- |
| 请求链、Guard、Interceptor | 进入/返回顺序、拒绝与短路、结果/error/panic 重放、Controller 不重复执行 |
| context、Scope、DI | 父取消与值、首次构造、实例身份、失败缓存、独立请求隔离、清理后不复活 |
| 输入绑定与校验 | 来源优先级、缺失/非法值、正文限制、完整 DTO 上的校验顺序、并发请求不串数据 |
| 异常和响应 | Filter 匹配、内部错误脱敏、响应提交状态、二次失败、编码和写出期间的资源有效性 |
| 应用生命周期 | 构造一次、启动失败回滚、取消、停机排空、资源释放次序及运行入口竞争 |
| 编译器和生成代码 | 实际生成与编译、跨包可见性、不同构造签名、nil/error、实例身份和诊断 |
| 共享状态和池化 | race、跨请求污染、旧引用、GC 清池、偶发大请求及保留内存 |

同时覆盖成功、失败和并发路径。优先补充跨组件边界或用户可观察的行为，避免仅重复实现细节的断言。编译器测试应实际编译生成结果，不能只用文本匹配证明正确。

改变异常覆盖等行为时，同步更新原有现状刻画测试。测试通过只代表已覆盖行为得到验证，不能把未实现能力或被跳过的测试计为通过。

## 执行正确性检查

在仓库根目录运行：

```sh
GIN_MODE=release go test ./...
GIN_MODE=release go test -race ./...
go vet ./...
```

完整测试包含本地端口和子进程 fixture，需要相应环境权限。可先使用包路径和 `-run` 缩小反馈范围，之后执行受影响模块及全量检查。定位用例时搜索源码，避免另行维护重复的函数索引：

```sh
rg -n '^func (Test|Benchmark)' route internal/runtime internal/adapter/gin internal/compiler
```

正常关闭验证完整响应结束后才清理资源；超时关闭验证连接中断、请求取消和错误返回，不要求忽略取消的 Handler 已退出。外部 Server 的所有者先排空，再关闭 App。

网络测试使用可观察的同步点和明确 deadline。测试取消、连接关闭和资源释放顺序时，避免依赖固定 sleep 推断完成。

慢网络探针使用 `t50` build tag，普通测试不包含它们。可单独执行：

```sh
GIN_MODE=release go test -tags=t50 ./internal/runtime -run TestTCPTimeouts
```

探针断言应随服务器配置和支持范围更新，不能把某个版本的超时默认值当作永久契约。

## 分层测量性能

| 层级 | 测量范围 | 解释边界 |
| --- | --- | --- |
| DI | 构造、缓存、解析与 release；深度、失败、Direct/反射路径 | 不含 HTTP、JSON 和业务 I/O；手工 Direct 场景不代替生成正确性测试 |
| Adapter | 路由、绑定、校验、拦截器及输出 | 直接 ServeHTTP 不含网络 |
| 完整 Server | TCP、keep-alive、真实并发、取消与停机 | 结合负载模型解释吞吐和尾延迟 |
| 长稳与过载 | 大小请求混合、慢客户端、资源压力及恢复 | 观察保留内存、GC、goroutine 和资源回落 |

执行现有基准：

```sh
GIN_MODE=release go test ./internal/adapter/gin ./internal/runtime -run '^$' \
  -bench 'BenchmarkHTTPComparison|BenchmarkInterceptorChain|BenchmarkContextInterceptorChain|BenchmarkRequestScopeDepth|BenchmarkHTTPHandler' \
  -benchmem -benchtime=300ms -count=3
```

正确性检查和性能计时分开运行，避免编译/race 的同机负载干扰测量。需要定位原因时，再采集 CPU、alloc 或 mutex profile。

Interceptor 基准中，原 BenchmarkInterceptorChain 测量 next()；BenchmarkContextInterceptorChain 的 Explicit 测量 next(ctx) 本身，Value 另包含业务 WithValue 分配，Filtered 对照启用 Filter 后的失败上下文记录成本。分别记录零层、1/4/8 层和串并行，正确性与计时分开执行。

middleware 恢复单独使用 `BenchmarkMiddlewareRecovery`，对照普通全局 Filter 开关、0/1/4/8 层 middleware、串行和并行。0层验证未使用的 Filter 不激活新边界。记录是否包含真实请求级 DI，不能把恢复层基准当成完整 DI 成本。

### 与直接使用 Gin 对照

```sh
GIN_MODE=release go test ./internal/adapter/gin -run '^$' \
  -bench '^BenchmarkHTTPComparison$' \
  -benchmem -cpu=1,10 -benchtime=200ms -count=3
```

现有基准比较简单响应、路由参数和查询读取，验证成功响应一致。它不涵盖请求级 DI、Interceptor 结果重放或完整异常契约，不能据此推断整个框架与 Gin 等价。此处是串行 Adapter 测量，改变 GOMAXPROCS 不等于并行压测。

专项对照实验不作为每次改动必须维护的正式测试。需要追加 JSON 或真实 TCP 对照时，先固定输入、响应和关闭语义，避免仅为性能数字积累重复夹具。TCP 测量应说明是否包含客户端和连接池；B/op 不能直接当作纯服务端分配，平均耗时不能当作尾延迟或生产容量。

### 保持可比性

记录 revision、Go 版本、GOOS/GOARCH、CPU/GOMAXPROCS、构建 tags、模式、命令与样本数。优化前后保持功能、输入和响应字节相同。多次采样比较，较小差异需考虑调度和测量噪声。

明确测试工具是否计入：每次创建 ResponseRecorder、request 或 buffer 会增加分配；复用这些对象的基准则不代表完整生产请求的内存开销。并行 ns/op 是总耗时除以总操作数，不是单请求延迟。

BenchmarkHTTPHandler 对照同一 endpoint 的 Adapter 和初始化后的应用 Handler，区分串行与并行，不含 TCP。运行层不包装 Handler 进行计数或取消桥接。历史 tracking 基准只适用于旧实现；比较时对齐入口与关闭契约，不能把空 Handler 的包装成本直接当成完整 HTTP 请求性能。

### 同时检查成本与资源

除了 ns/op，还要检查 B/op、allocs/op、保留 heap、GC CPU 和不同核数的趋势。池化降低分配也可能增加常驻内存；测试 GC 清空池、偶发大请求及并发下的行为，保证清理引用和实例隔离。

真实负载记录成功率、吞吐、p50/p95/p99、取消/停机耗时和资源回落。不要以容易抖动的单次纳秒值作为通用 CI 的唯一门槛，也不要把微基准外推为容量承诺。

## 变更验收

实现、回归测试、受影响文档和兼容说明一起审查。性能优化保持请求契约；行为修正明确迁移影响。测量报告独立保存环境、结果和限制，不把某台机器的数字写成框架保证。

跨框架比较另行固定语言运行时、框架/adapter 版本及等价功能，并分别实测；源码阅读或单侧基准不能证明两端性能高低。

未知路径分派通过 `BenchmarkNotFound` 单独测量无 Filter 与普通全局 Filter、串行与并行场景；用 `BenchmarkMiddlewareRecovery` 同时检查匹配成功的请求不受 NoRoute 改动影响。对比默认纯文本与 JSON 404 时必须说明响应格式不同，不能把额外编码成本归因于路由查找。NoRoute 的默认响应、decline、Filter panic、已提交/Abort、倒序匹配与 scoped Filter 隔离纳入既有回归测试。错误响应编码优化还需对照既有 JSON 输出，覆盖特殊字符和非法 UTF-8，保持响应字节与 Content-Type。

HTTP 故障日志用 `BenchmarkHTTPErrorLogging` 对比 Off、Disabled（Error 级别关闭）、Empty（空 Handler）、JSON/Text（编码后丢弃）和 File（同步文件输出，无 fsync/日志采集）。正常请求同时覆盖 Filter/Interceptor 和 middleware 恢复边界；故障覆盖普通错误、panic、编码与写出。计时清除开发监督标记，不将开发访问日志的额外成本算入生产路径。文件测试只代表本机输出成本，不能替代生产 sink 的背压评估。正确性验证另覆盖开发监督模式、原始原因、去重、无敏感请求数据自动采集、Handler 自身 panic、级别关闭、配置冻结和并发隔离。

HTTP Server 配置用 `TestHTTPOptions`、`TestServerTransportOptions` 和已配置参数的 `TestServerShutdownParity` 验证实际字段、慢 header/body、idle、写超时、header 上限及排空；零值继承、负值禁用、header 限额与 body 限额分离、写超时不强杀业务分别验证。公共 API 覆盖初始化期间冻结、值复制、实例隔离及外部 Server 边界。

`BenchmarkHTTPServerOptions` 比较 Native/Nestix、Default/Configured 的真实 TCP 串行/并行；使用相同 Handler、BaseContext 和连接复用参数，Native 不使用 httptest.Server 的 ConnState 跟踪。`BenchmarkHTTPHandler` 继续检查真实框架 Handler 路径的前后分配。必须将默认配置的框架变化与主动启用 net/http deadline 的成本分开，TCP 客户端/服务端同机数据也不能视为生产 p99。

停止预算配置以 `TestApplicationStopTimeout` 通过公开入口和真实 TCP 验证强制关闭、客户端截断与短 Close 等待后的正常排空；配置校验、实例隔离、恢复默认和初始化期间冻结补入既有测试。启动回滚另验证父 deadline 与默认/自定义 StopTimeout 组合，确保回滚预留没有继承过期的父 context。`BenchmarkApplicationStopTimeout` 比较默认/配置预算后的真实 App.Handler，基线与候选交替并反转顺序运行，不混入停机耗时。

请求超时用 `BenchmarkRequestTimeout` 对比 Disabled、Enabled、Exempt 的串行/并行路径，Exempt 保留另一条已启用路由以覆盖全局超时与单路由豁免的混合配置。另用原 `BenchmarkInterceptorChain` 检查未启用路径前后分配。记录请求与 Writer 在计时外创建/复用，不包含 TCP、真实业务和 payload 分配。

`BenchmarkRequestTimeoutBinding` 增加 URI/query、JSON、form 的开关对照，读入源和响应 Writer 在计时外创建，并在每次请求前重置读入位置。优化前源码通过临时 overlay 重放同一份基准，分别报告正常请求和启用超时的收益。不能仅凭空 DTO 的通道优化结果宣称正文接口有同等耗时收益。当前实现没有超时执行登记锁/计数，不能将其描述为仅用原子操作替换了锁。

正确性使用真实 HTTP 客户端验证：业务被同步点阻塞时，客户端已经读到完整 408，而非只调用过写响应函数。覆盖 deadline 到达、客户端取消、较早父 deadline、业务自行返回 DeadlineExceeded、Interceptor 较短 deadline、迟到结果/panic、绑定 panic 重放、跨请求污染与 Scope 保留/释放。停机另验证 HTTP 提前返回后 Close 不等待业务、可以先停止资源，但不提前释放 Scope；业务退出后缓存才清理。并发过载、资源回落和长期 heap/GC 验证留到 P7，不将短时功能测试当作压力验收。
