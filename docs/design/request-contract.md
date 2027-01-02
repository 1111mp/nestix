# ADR-001：请求执行与应用生命周期

状态：已采纳。默认使用 HTTP 同步请求模型；可选请求超时的执行所有权见下文。

## 背景与决策

Nestix 使用编译期模块图、生成的类型化调用和 Fx 单例生命周期组织应用。请求级实例采用惰性构造与独立缓存，请求组件按同步链路执行。

这种方式把模块分析留在编译阶段，减少未使用依赖的请求开销，同时保持清晰的实例身份和释放时机。业务接入方式见 [请求生命周期指南](../guides/request-lifecycle.md) 和 [作用域指南](../guides/injection-scopes.md)；验证方式见 [验证方法](verification.md)。

## 请求契约

以下约束在内部重构和性能优化时持续保持。编号用于讨论和回归定位，不代表开发阶段。

| ID | 契约 |
| --- | --- |
| RC-01 | Middleware→Guard→Interceptor 前置→输入绑定→Pipe→校验→Controller→Interceptor 后置。拒绝或短路后不运行剩余下游；外层已经进入的组件仍按正常栈返回。 |
| RC-02 | 请求级 Provider/Controller 在首次使用时构造。Guard 拒绝、Interceptor 缓存短路、绑定或校验失败，可跳过尚未使用的 Controller 及其依赖。 |
| RC-03 | 同一请求、同一注册节点共享一个实例，独立请求隔离。构造 error 缓存，panic 后不重试同一工厂。 |
| RC-04 | Scope 覆盖 endpoint 同步执行、异常 Filter 和响应编码/写出。endpoint 返回时清理缓存引用；middleware 后置不解析 endpoint Scope。存储复用不能使旧 context 指向新请求。 |
| RC-05 | Guard 从输入 context 派生放行 context；组件用自己的 ctx 读取派生值与取消信号。ExecutionContext 保留原始 HTTP request，request.Context() 不自动替换为 Guard/Interceptor context。 |
| RC-06 | Next 支持 next() 沿用当前层 context 和 next(ctx) 显式派生；同步、至多执行一次下游。重复合法调用重放首次结果、error 或同一个 panic，不重试 Controller；不支持并发 next 或返回后调用。 |
| RC-07 | 每请求独立 DTO，Body→query/URI→Pipe→标签/自定义校验。绑定由声明的输入来源决定；无正文输入可跳过正文解析。字节限制覆盖框架 JSON/form 绑定。 |
| RC-08 | endpoint Filter 从 Method→Controller→Global 倒序匹配。decline 继续匹配，接受即拥有响应；Filter 自身失败不重新进入同一匹配链。 |
| RC-09 | 普通成功值完整 JSON 编码后写出，默认 200，字符串也是 JSON。提交后失败不追加第二份错误 JSON；默认错误响应不暴露原始内部细节。 |
| RC-10 | 共享元数据只读，请求状态独立。默认单例组件由业务保证并发安全，请求级 resolver 按同步方式使用。 |
| RC-11 | Transient 按消费实例隔离；同一消费者重复注入相同注册复用一个实例。依赖 RequestScoped 时传播请求作用域，仅注入 Transient 不改变消费者生命周期。 |

### 惰性构造与 context

“可跳过构造”取决于依赖是否已被其他组件使用。Guard、Pipe 或 Interceptor 依赖同一注册时，会在该组件首次使用它时触发构造。先构造的对象不会自动获得后续 Guard 或 Interceptor 才派生的值；后续派生不重建已有实例。

使用原始 request 可以读取协议数据；使用组件 ctx 才能获得 Guard 派生的身份和取消信息。两者保留各自语义，避免为传递业务值而反复复制 HTTP request。

Next 的可变参数只接受零或一个 context；nil（含 typed nil）或多个参数返回可由 errors.Is 判断的 route.ErrInvalidNextContext，不消耗下游执行机会。首次执行前还检查 context 是否保留当前 HTTP request 身份，拒绝 Background 或其他请求的 context；这不能证明自定义 context 保留了所有 Scope 和父取消关系。应始终从传入的 ctx 派生。后续合法调用只重放首次结果，不切换 context；参数数量与 nil 检查仍然执行。

派生 context 传给后续 Interceptor、Pipe、Controller 和首次解析的请求工厂。原始 request.Context() 不变。下游错误或 panic 传播给 Filter 时保留诊断 context；成功下游返回后恢复当前层的诊断位置，因此外层自行失败使用外层 context。错误被重新包装时保留仍在传播的下游诊断位置，不尝试推断错误的业务来源。Filter 执行时其中的事务可能已完成、span 已结束，deadline 也可能已取消。诊断引用在响应处理结束时解除。单独通过 next(ctx) 派生的取消采用合作传播，框架不强制终止忽略取消的业务代码，也不自动指定超时响应；显式配置的请求超时见下节。

### 可选业务请求超时

SetRequestTimeout 设置默认业务预算，SetRequestTimeoutFor 按精确方法与无前缀模板覆盖；零禁用、负数拒绝、配置冻结后返回错误，未知模板在初始化时失败。只有实际启用的 endpoint 使用独立执行，未启用 endpoint 不增加 timer 或 goroutine；超时配置不添加 HTTP Handler wrapper。

超时执行保留 RC-01/02/03/06 的顺序、惰性与单次 Next 语义。无正文输入的 URI/query 绑定在业务执行中使用私有快照；正文绑定在 HTTP goroutine 上按原位置完成，业务等待交接后再执行 Pipe/校验/Controller，网络正文读取不被业务 deadline 中断。正文请求与完成结果共享通道，正文回复通道按需分配；HTTP 绑定期间业务暂停，临时 Writer/Body 在回复前恢复，业务不能并发访问真实 Writer。业务使用请求快照（Header、URL 等独立复制），其 Body 在业务代码中为 NoBody，context 带有请求 deadline。这是启用超时时对 RC-05 的显式补充；默认请求身份保持不变。

业务完成后把响应处理和 Scope 清理所有权交给 HTTP goroutine，Filter/mapper/编码保持既有策略，均不被业务预算中断。到期则取消业务 context，在 HTTP goroutine 上直接返回 408 REQUEST_TIMEOUT，不进入 Filter/mapper，不等待业务结束。父级 deadline 到期同样返回 408；父级取消结束等待而不写超时 JSON。未到框架 deadline 时的业务 error 不被重分类。

响应提前结束后，RC-04 的 Scope 释放点延至业务退出；迟到返回值丢弃，panic 恢复并记录，普通迟到故障只作诊断。Next 在业务执行 goroutine 内仍同步，组件不得自行跨 goroutine 共享可变请求状态。正常请求的 Scope 仍覆盖 Filter/响应编码。

不为分离的业务执行新增计数、关闭标记、登记锁或停机等待。Close 沿用 net/http 的 HTTP 排空与资源停止顺序，不等待已提前结束 HTTP 请求的业务；共享资源可能在其退出前关闭。业务负责响应取消、清理和共享资源的使用协调，Scope 缓存有效不等于所引用资源仍可用。没有针对旧 Handler 的额外关闭后 503 保证，调用方仍须先停止使用 Handler。

### 实例和资源所有权

Scope 负责缓存实例与解除引用，业务负责数据库事务、文件、连接等资源的关闭。Scope 有效不代表业务对象仍处于可用状态，例如事务可能已由调用方关闭。

请求内 goroutine 由业务协调完成，并保证其持有对象并发安全；返回后不得继续访问请求对象、Scope 或 Next。默认单例字段不得保存当前用户或 DTO。

### 异常与提交边界

当前 endpoint 的 Guard、Interceptor、绑定、校验、Controller、请求级工厂错误及未提交的成功响应 JSON 编码失败可进入 Filter。middleware panic 使用独立的普通全局 Filter 列表，不使用 endpoint 的方法/控制器 Filter；未知路径以 `route.NotFoundError` 进入同一普通全局 Filter 列表，默认返回 JSON 404 NOT_FOUND，不调用业务 mapper。

响应编码 error 或 panic 使用独立的 route.ResponseEncodingError 分类；Cause 为显式可信诊断入口，不通过 Unwrap 自动参与业务错误匹配。编码 panic 只携带安全的 PanicError 分类。Filter decline 后默认 500，不使用业务 mapper；catch-all Filter 也可收到这类错误，明确接受时拥有最终安全响应。编码失败分派前清除旧内容与 Location 头，保留其他头；提交后不重新分派。编码阶段使用执行链返回的 context，Scope 仍有效，已结束的 Interceptor 资源不恢复。

普通全局 Filter 在启动时筛选，保留既有相对顺序和实例；需要 endpoint Scope 的 Filter 不参与 middleware 恢复或未知路径分派并提示一次。仅在同时有用户 middleware 和普通全局 Filter 时启用新边界，不为此增加请求级 Scope 或共享计数。middleware panic 转成安全 PanicError，无人接受时默认 500；c.Error 继续保持 Gin 的诊断语义。未知路径通过 Gin NoRoute 单独处理，不在匹配成功的 endpoint 上增加处理步骤；NoRoute 自身 Filter 失败独立兜底，不作为 middleware panic 二次分派。

启用 middleware 恢复时，endpoint 内部 Filter/mapper 的失败先安全兜底再返回，外层 middleware 的 c.Next 后置逻辑可以继续执行；这些失败不重新作为 middleware panic 分派。middleware 自身 panic 按 Go 栈展开，清理应使用 defer。异常阶段可获取 HTTP 请求，不能假定存在控制器/方法元数据。PanicError 统一表示请求 panic，不暴露原始值。

Filter decline 只决定是否继续匹配，不把 Filter 变成后置 middleware。Filter、mapper 或编码器自身失败时应避免递归处理。响应一旦提交，后续失败不能追加错误 JSON；诊断时需区分提交与完整发送，不能仅凭状态码判断响应完整。

### HTTP 故障诊断

应用默认使用 New 时捕获的 slog.Default，SetErrorLogger 在配置冻结前替换或关闭。故障诊断与客户端安全错误分离：panic、编码/写出失败以及无人映射的内部错误保留内部原因，普通已处理业务错误和 404 不自动记录。panic 堆栈仅在 Error 级别启用后采集；不自动采集正文、凭据、headers 或完整 query。status_at_fault 表示捕获时状态，不承诺最终状态或客户端完成。

超时业务执行不持有真实响应 Writer，其故障记录使用 status_at_fault=0、committed=false 表示该执行边界无法读取响应状态，不能据此推断客户端尚未收到 408。

仅记录既有捕获边界，不为细分阶段新增请求状态或 Scope。日志同步执行，Handler 自身 panic 不改变响应且不递归报告。相同故障不跨边界重复报告；Filter/mapper 随后产生的独立故障可另记。该能力不引入统一 observer、请求完成事件或异步日志队列；开发监督访问日志独立，生产与开发使用相同故障语义。

## 应用生命周期契约

| ID | 契约 |
| --- | --- |
| LC-01 | New 记录声明；Init 构造、检查并启动应用但不监听。相同生成图的不同应用拥有各自实例，业务主动共享的值除外。 |
| LC-02 | 应用图只初始化一次，监听最多一次。启动失败保留错误并回滚；正常停止先排空 HTTP，再停止业务资源。 |
| LC-03 | 并发 Init 共享第一次尝试，其他等待者取消不改变该尝试。Handler 仅在初始化成功且尚未关闭时可取得。 |
| LC-04 | 并发 Close 共享清理，当前等待者取消不会遗弃资源。关闭与初始化交错时取消启动、不再监听；关闭后不重启实例。 |
| LC-05 | 初始化开始时冻结独立配置快照；旧 void 配置入口修改时明确 panic，可失败配置入口返回冻结错误，不部分更新已注册的路由。 |

Listen 与公开 Init/Handler/Close 共用生命周期内核。自有 HTTP server 由 http.Server.Shutdown 停止监听、关闭空闲连接并等待活跃请求完成；框架不额外计数请求。Close 的 context 限制当前等待，共享清理使用应用停止预算；成功 Init 的 context 取消不等于应用被关闭。

SetStopTimeout 在初始化前配置共享停止阶段预算；正数替换、零恢复默认15秒、负数拒绝，冻结后返回 ErrConfigurationFrozen。直接复用 Fx.StopTimeout，不改写运行时停机流程或请求处理链。预算从初始化/监听协调后开始用于 HTTP 排空和资源停止，现有清理预留和启动回滚预留保持原算法。它不是整个 Init/Close 的硬时限，也不发现任意 Provider.Close。调用者 Close(ctx) 的等待限制和外部 Server 所有权保持不变。

正常排空后才执行已注册的资源停止 hooks。超时后取消自有服务的 BaseContext 并强制关闭连接，随后在剩余预算内尽力清理资源、返回错误；不保证业务 Handler 已退出。WebSocket 等被接管连接需要持有者单独管理。

外部 HTTP server 的所有者须先停止接收并排空，再调用 App.Close；测试直接调用 ServeHTTP 时也须先等待返回。Handler 保留调用者原请求与 context，不关联应用取消。关闭后不能重新取得 Handler；此前取得的 Handler 不会被撤销，也不承诺自动返回 503，调用方必须停止使用。

构造器和 hooks 不得同步关闭自身应用；hook context 的自重入会明确返回错误。生成 assembly 仍是进程级声明图，不能通过传入任意 root 在运行时重新解析另一份模块图。实际用法见[应用生命周期指南](../guides/application-lifecycle.md)。

### 自有 HTTP Server 配置

ServerOptions 仅配置 Listen/ListenContext 拥有的 net/http.Server，五个传输字段按值复制并在初始化开始时冻结。默认维持 ReadHeaderTimeout=5秒，其余字段为零。SetServerOptions 完整替换，不按零值合并；DefaultServerOptions 返回独立默认值。HTTP 超时的零值继承及负值禁用沿用标准库语义，MaxHeaderBytes 负值在配置入口拒绝；冻结后返回 ErrConfigurationFrozen，不改变已有配置。

参数在构建 Server 时一次性赋值，不新增框架层请求 wrapper、Scope、timer、计数或锁；配置启用的连接 deadline 由 net/http 管理，不等于业务 context deadline。Handler、BaseContext 及关闭流程继续由框架管理。外部 Server 不受此配置影响。socket 层错误可能早于 Handler，不保证经过 Filter。实际用法见[HTTP Server 配置](../guides/http-server.md)。

## 设计取舍

| 选择 | 收益 | 边界 |
| --- | --- | --- |
| 编译期图与类型化调用 | 提前发现图错误，减少运行时扫描和调用开销 | 动态注册与替换必须符合已生成图的类型和可见性 |
| 请求级惰性构造 | 拒绝、缓存短路或输入错误可跳过未使用依赖 | 构造时机取决于首次消费者 |
| endpoint Scope | 缓存和清理边界明确，无关路由可避免局部组件的缓存成本 | middleware 后置和后台任务不能延续解析 |
| 同步、单次 Next | 避免重复 Controller 副作用，便于保持身份和释放顺序 | 不提供隐式重试、异步 next 或并行 resolver |
| 完整 JSON 编码后提交 | 编码失败前保留安全响应的机会 | 大响应需要完整编码缓冲 |

## 与 NestJS 的关系

语义参考固定在 NestJS v12.8.0 提交 `4c54628262b57b439b64f93efa6941e6eef45e20`，用于说明决策来源，不作为运行依赖或最新版本声明。

- NestJS 的 [请求级代理](https://github.com/nestjs/nest/blob/4c54628262b57b439b64f93efa6941e6eef45e20/packages/core/router/router-explorer.ts#L501) 在 Guard 前加载请求树；Nestix 保留首次使用时构造。
- NestJS 的 [默认 parser](https://github.com/nestjs/nest/blob/4c54628262b57b439b64f93efa6941e6eef45e20/packages/core/nest-application.ts#L284) 早于 route Guard；Nestix 的框架绑定位于 Guard/Interceptor 后。
- NestJS 的 [Interceptor 实现](https://github.com/nestjs/nest/blob/4c54628262b57b439b64f93efa6941e6eef45e20/packages/core/interceptors/interceptors-consumer.ts) 使用 AsyncResource 和 Observable；Nestix 使用显式 Go context 和单次 Next。
- NestJS 的 [实例存储](https://github.com/nestjs/nest/blob/4c54628262b57b439b64f93efa6941e6eef45e20/packages/core/injector/instance-wrapper.ts#L105) 使用 ContextId/WeakMap；Nestix 的缓存需要按 Go 的引用和复用规则显式清理。

行为相似不代表运行机制相同。扩展并发、上下文或响应模型时，应重新确认实例、资源和提交边界，并以回归测试保护兼容性。
