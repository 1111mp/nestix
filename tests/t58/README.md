# T57/T58 · 生成入口五组对照

从候选提交的仓库根目录执行。需要 Git 中可访问 e71a14b、3bb5abb、HEAD，以及 Go、Bash、tar。使用空目录，避免混用旧数据。

```bash
set -eu
d=$(mktemp -d)
export GOWORK=off PATH="$d:$PATH"
GOBIN="$d" go install golang.org/x/perf/cmd/benchstat@v0.0.0-20261209194708-331cfee220ce
bash tests/t58/build.sh "$d"
bash tests/t58/measure.sh "$d"
bash tests/t58/legacy.sh "$d"
bash tests/t58/profile.sh "$d" > "$d/out/profile.log"
go test -race -count=1 . ./route ./internal/adapter/gin ./internal/runtime ./tests/t52
(cd "$d/candidate/probe" && GIN_MODE=release go test -race -count=1 -overlay=.nestix/generated/overlay.json .)
go test -count=1 ./internal/compiler -run '^TestLayout(ExecutionAuthorization|ComponentContext|Pipes)$'
go vet ./internal/adapter/gin
cat "$d/out/changes.txt"
```

- 三个 Git 快照各自运行 compiler.Generate、编译 overlay，由 InstallV1、runtime.Assembly、Fx 和 App.handler 构造真实控制器。testdata 下两个桥接文件只复制到临时源码树，避开 TCP 和监听生命周期，无新公共 API。原有 BenchmarkHTTPComparison 保留。
- Gin 与 Equivalent 用 #56 二进制，共用九条路径、恢复中间件、错误处理、严格 URL 解码、JSON 编码和 c.Data 输出。Gin 手写直接读参数，仅 Validate 路径校验。Equivalent 另用相同的 RequestContext、独立 Request、手写强类型 DTO 和逐请求 Gin 校验，模拟本组输入的语义。只有 Nestix 走生成控制器调度。每个请求均校验状态、完整响应头及响应体后再做基准。为对齐 Content-Length，本轮手写组与 #56 的 c.JSON 数字不可互换。
- 复用只读 GET 请求，清空 writer 头部并丢弃响应体。12 轮循环移位，每个子项 100 ms，单进程串行。out/raw.log 保留原始轮次，stats.txt 为五组 benchstat，changes.txt 比较候选与 #56，gap.txt 比较候选与等价组。单独采样每组 20,000 次，采样率 32 字节，A-B 表示 B 减 A。采样含启动噪声，不能用采样计时替代基准。
- Path、Query、DTO 分别绑定路径、查询、两者。Validate 增加 required 和 oneof。Request 重建独立请求并取 Method，Header 通过相同 API 取 Accept，Read 组合 DTO 与 Header。Malformed、Invalid、Missing 分别测非法转义、校验拒绝、业务拒绝。各路径响应长度和分配可能不同，不能直接按差值归因。微基准不推断 RSS、GC、尾延迟或生产吞吐。

## 第二轮结果

Apple M1 Max，darwin/arm64，Go 1.27.5，Gin 1.12.0 release，GOMAXPROCS=1，GOGC=100，无内存上限。12 轮中位数，依次为 ns/op、B/op、allocs/op。

|生成入口场景|手写 Gin|等价 Gin|e71a14b|3bb5abb|候选|
|---|---|---|---|---|---|
|Simple|428 / 120 / 6|730 / 568 / 9|836 / 616 / 10|771 / 568 / 9|766 / 568 / 9|
|Unread|450 / 120 / 6|895 / 648 / 11|1163 / 1064 / 14|936 / 648 / 11|939 / 648 / 11|
|DTO|567 / 152 / 8|1121 / 744 / 16|1980 / 1624 / 25|1990 / 1624 / 25|1165 / 744 / 16|
|Read|611 / 192 / 8|1615 / 1680 / 21|2489 / 2560 / 30|2467 / 2560 / 30|1649 / 1680 / 21|

Read 相比 #56 耗时下降 33.16%（p<0.001），减少 880 B 和 9 次分配。等价 Gin 与候选耗时差异不显著（p=0.385），相对手写仍多 1038 ns、1488 B、13 次。单测 Path 从 1112 B 降到 680 B，Query 从 1544 B 降到 696 B。Request 维持 1544 B，Header 维持 1560 B。Simple 和 Unread 未见显著变化。

Read 的差分 pprof 显示，20,000 次请求中 fieldPlan.bind 累计少约 17,143 KiB，涉及 URI map、查询解析的堆分配及反射临时对象。仍执行 url.ParseQuery，保留解码错误。对比手写 Gin，候选的 ExecutionContext.Request 和 Route.RequestContext 分别多约 17,491 KiB 和 10,285 KiB，主要为独立请求重建与捕获。快照保留原有捕获时点和跨调用隔离。当前仅加速普通内置字符串，字段索引仍通过反射赋值，路径扫描成本随参数和字段数相乘。复杂类型、嵌套、指针、自定义转换和默认值选项整组回退。

## #56 原口径复跑

legacy.sh 用未修改的 BenchmarkHTTPComparison（手写 route.Of 和 Gin c.JSON），三组交错各 12 轮，每项 200 ms，见 out/legacy。Read 手写 Gin、#56、候选分别为 515.4 / 128 / 6、2426 / 2560 / 30、1618 / 1680 / 21。候选相对 Gin 多约 1103 ns、1552 B、15 次，超过建议增量上限约 153 ns、336 B、3 次。Simple 与 Unread 分配不变，耗时分别增加 1.49%（p=0.017）和 0.93%（p=0.028），生成入口没有复现显著差异。保留这一回退风险，三项预算均未通过。
