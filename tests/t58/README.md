# T57/T58 · 六组对照与请求快照

从候选提交的仓库根目录执行。需要 Git 中可访问 e71a14b、2b47465、9ed78fe、HEAD，以及 Go、Bash、tar。使用空目录，避免混用旧数据。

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
go vet ./route ./internal/adapter/gin
cat "$d/out/changes.txt"
```

- 四个 Git 快照各自运行 compiler.Generate、编译 overlay，由 InstallV1、runtime.Assembly、Fx 和 App.handler 构造真实控制器。testdata 下两个桥接文件只复制到临时源码树，避开 TCP 和监听生命周期，无新公共 API。原有 BenchmarkHTTPComparison 保留。
- Gin 与 Equivalent 用 #56 二进制，共用九条路径、恢复中间件、错误处理、严格 URL 解码、JSON 编码和 c.Data 输出。Gin 手写直接读参数，仅 Validate 路径校验。Equivalent 另用相同的 RequestContext、独立 Request、手写强类型 DTO 和逐请求 Gin 校验，模拟本组输入的语义。只有 Nestix 走生成控制器调度。每个请求均校验状态、完整响应头及响应体后再做基准。为对齐 Content-Length，本轮手写组与 #56 的 c.JSON 数字不可互换。
- 复用只读 GET 请求，清空 writer 头部并丢弃响应体。12 轮循环移位，每个子项 100 ms，单进程串行。out/raw.log 保留原始轮次，stats.txt 为六组 benchstat，changes.txt 比较候选与 #58，gap.txt 比较候选与等价组。单独采样每组 20,000 次，采样率 32 字节，A-B 表示 B 减 A。采样含启动噪声，不能用采样计时替代基准。
- Path、Query、DTO 分别绑定路径、查询、两者。Validate 增加 required 和 oneof。Request 重建独立请求并取 Method，Header 通过相同 API 取 Accept，Read 组合 DTO 与 Header。Malformed、Invalid、Missing 分别测非法转义、校验拒绝、业务拒绝。各路径响应长度和分配可能不同，不能直接按差值归因。微基准不推断 RSS、GC、尾延迟或生产吞吐。

## 第三轮 · 捕获与独立重建

原口径在 out/legacy，保留 BenchmarkHTTPComparison、route.Of 和 c.JSON，每项 200 ms。e71a14b 尚无该基准，因此四棵临时树统一复制当前 comparison_test.go 和额外的 equivalent_test.go。后者同样使用 c.JSON，加上 RequestContext、手写 DTO、校验与独立 Request。先核对状态、响应体和响应头，单独断言成功时框架额外写入 Content-Length。两套测试的手写和等价组均固定用 #56，等价组包含当时的快照成本。原预算只看原口径同轮手写组，生成入口单列。

候选在 Guard 前一次捕获，私有 context 保存元数据，其他键、取消和期限交给父上下文。仅含 Path 和 RawQuery 的 URL 存两段字符串，复杂 URL 保留完整副本。最多两个单值头随快照一起分配，其他非空头仍走通用打包。每次 Request 都新建请求和独立的可变字段，小头场景把 URL 与值放在同一块内存，保留其中一方会延长另一方的存活期。没有池化或跨请求复用。复杂 URL 额外分配完整 URL，不能把小头结果外推到所有流量。

Apple M1 Max，darwin/arm64，Go 1.27.5，Gin 1.12.0 release，GOMAXPROCS=1，GOGC=100，GOMEMLIMIT=off。候选实现 a76bfe5，#56 实测 3bb5abb，与 dev 中 2b47465 的 Git tree 相同，脚本使用后者。每格为 12 轮中位数，依次为 ns/op、B/op、allocs/op。

|原口径|手写 Gin|等价 Gin|e71a14b|#56|#58|候选|
|---|---|---|---|---|---|---|
|Simple|298.95 / 40 / 3|595.05 / 488 / 6|790.7 / 616 / 10|723.65 / 568 / 9|722 / 568 / 9|607.05 / 376 / 7|
|Unread|323.2 / 40 / 3|759.55 / 568 / 8|1084.5 / 1064 / 14|884.4 / 648 / 11|883.7 / 648 / 11|707.5 / 440 / 7|
|Read|498.65 / 128 / 6|1425 / 1616 / 19|2310.5 / 2560 / 30|2307.5 / 2560 / 30|1552.5 / 1680 / 21|1344 / 1472 / 16|

|真实生成入口|手写 Gin|等价 Gin|e71a14b|#56|#58|候选|
|---|---|---|---|---|---|---|
|Simple|416.3 / 120 / 6|701.95 / 568 / 9|803.6 / 616 / 10|743.65 / 568 / 9|742.45 / 568 / 9|621 / 376 / 7|
|Unread|432.25 / 120 / 6|866 / 648 / 11|1112 / 1064 / 14|903.4 / 648 / 11|905.1 / 648 / 11|718.9 / 440 / 7|
|Path|432.2 / 120 / 6|920.45 / 680 / 13|1300 / 1112 / 17|1300 / 1112 / 17|954.15 / 680 / 13|781.15 / 472 / 9|
|Query|523.6 / 136 / 7|1015.5 / 696 / 14|1629.5 / 1544 / 21|1643 / 1544 / 21|1052 / 696 / 14|867.05 / 488 / 10|
|DTO|551.75 / 152 / 8|1082 / 744 / 16|1895.5 / 1624 / 25|1899.5 / 1624 / 25|1124.5 / 744 / 16|950.5 / 536 / 12|
|Validate|690 / 168 / 9|1076 / 696 / 14|1689 / 1544 / 21|1696 / 1544 / 21|1112.5 / 696 / 14|925.15 / 488 / 10|
|Request|438.55 / 120 / 6|1277 / 1544 / 16|1509.5 / 1960 / 19|1314.5 / 1544 / 16|1311.5 / 1544 / 16|1095.5 / 1336 / 11|
|Header|460.8 / 136 / 6|1306 / 1560 / 16|1526.5 / 1976 / 19|1344.5 / 1560 / 16|1333 / 1560 / 16|1113 / 1352 / 11|
|Read|597.1 / 192 / 8|1541 / 1680 / 21|2369 / 2560 / 30|2357.5 / 2560 / 30|1590 / 1680 / 21|1381 / 1472 / 16|
|Malformed|848.45 / 496 / 11|1212 / 1024 / 16|1286.5 / 1104 / 18|1277.5 / 1104 / 18|1254 / 1056 / 17|1078 / 848 / 13|
|Invalid|1227.5 / 744 / 18|1599 / 1272 / 23|2239.5 / 2120 / 30|2218.5 / 2120 / 30|1616.5 / 1272 / 23|1446 / 1064 / 19|
|Missing|831.15 / 480 / 10|1779.5 / 1968 / 23|2474 / 2496 / 31|2456 / 2496 / 31|1819.5 / 1968 / 23|1688 / 1904 / 19|

### #57 原口径增量逐项验收

|场景|耗时增量 / 上限 (ns)|字节增量 / 上限 (B)|分配增量 / 上限 (次)|
|---|---|---|---|
|Simple|308.1 / 225 未通过|336 / 264 未通过|4 / 3 未通过|
|Unread|384.3 / 295 未通过|400 / 304 未通过|4 / 4 通过|
|Read|845.35 / 950 通过|1344 / 1216 未通过|10 / 12 通过|

原口径三场景对 #58 分别快 15.92%、19.94%、13.43%，真实入口分别快 16.36%、20.57%、13.14%（均 p<0.001）。真实入口相对手写的增量依次为 204.7 / 256 / 1、286.65 / 320 / 1、783.9 / 1280 / 8。按同一上限参考，Simple 全部满足，Unread、Read 分别超 16 B、64 B。不能据此判定原口径通过。

### 候选减 #58 的差分 pprof

每项 20,000 次，按函数累计值 cum 读数，分别为 alloc_space（字节）和 alloc_objects（对象）。所有数字均为采样估计。

|场景与函数|原口径|生成入口|
|---|---|---|
|Simple RequestContext|−3,820,150 / −39,611|−3,822,458 / −39,726|
|Unread RequestContext|−4,138,502 / −79,473|−4,130,231 / −79,157|
|Read RequestContext|−4,123,412 / −79,108|−4,134,255 / −79,361|
|Read ExecutionContext.Request|+5,320 / −19,758|+2,399 / −19,980|

Read 的 208 B/op 降幅主要来自快照捕获，重建每次少分配一个对象，字节差异接近采样噪声。相对手写组，生成入口的 Request 仍累计多约 17,496 KiB，RequestContext 多约 6,250 KiB。旧 headers 函数内联位置发生变化，单看 flat 会高估收益。Missing 的空查询保留 ForceQuery，走完整 URL 分支，仅少 64 B 和 4 次分配。

## 第二轮结果（历史）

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

第二轮的 legacy.sh 用未修改的 BenchmarkHTTPComparison（手写 route.Of 和 Gin c.JSON），三组交错各 12 轮，每项 200 ms，见 out/legacy。Read 手写 Gin、#56、候选分别为 515.4 / 128 / 6、2426 / 2560 / 30、1618 / 1680 / 21。候选相对 Gin 多约 1103 ns、1552 B、15 次，超过建议增量上限约 153 ns、336 B、3 次。Simple 与 Unread 分配不变，耗时分别增加 1.49%（p=0.017）和 0.93%（p=0.028），生成入口没有复现显著差异。保留这一回退风险，三项预算均未通过。
