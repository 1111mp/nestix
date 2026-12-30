# T56 · 订单事务与身份隔离

基线为 dev@2f8fb64。项目使用独立 Go 模块，SQLite 驱动 github.com/mattn/go-sqlite3 v1.14.52 仅供本项目使用。集成验证需要 Go 1.26.4+、CGO、C 编译器、Python 3.10+（含 sqlite3）和本机回环网络。仓库根目录执行以下命令。

```sh
python3 -B tests/t56/check.py
(cd tests/t56 && go vet ./... && go test -race -count=10 ./orders)
(cd tests/t56 && CGO_ENABLED=0 go test -count=1 -run '^TestReplaceRepository$' ./orders)
```

根模块的 `go test ./...` 不会进入这里。脚本先在子模块用本地 replace 运行竞态测试，再复用 scripts/platform_check.py 和 local_proxy.py 将工作树源码打包到临时代理。快照版本 v0.1.0 只用于本地 CLI 和框架版本匹配。仅在副本移除 replace、调整版本，用 nestix build 生成 modular 布局并启动独立二进制。HTTP 验证用普通构建，竞态检测覆盖 Go 测试。

## 验收与复查

- 根模块用 appconfig.ForRoot 注入数据库地址及每轮随机生成的两枚测试令牌。users 从 Authorization 解析请求级身份，BuyerGuard 拒绝无效身份与只读角色。每次下单都故意提交 owner=bob，实际归属由服务端决定。
- orders 先写入订单，再将同一个 sql.Tx 传给 products.Stock，用带 stock>0 条件的 UPDATE 扣库存。跨模块直接导出并注入同一接口。TestRollback 在 Reserve 内查询到未提交行的 owner=alice，再调用真实库存实现；库存为零，返回 ErrSoldOut，独立连接查到订单总数为 0。
- 初始库存 1。无效令牌 401，只读下单 403，均无订单。SQLite 触发器抛出含 SQL 和模拟凭证的错误，全局 Filter 只返回 500 和 ORDER_FAILED，库存与订单不变。正常下单返回 200、归属 alice，库存归零。再次下单返回 409 和 OUT_OF_STOCK，仍只有原订单。
- 仅把库存重置为 1。32 个线程交错读取 /users/me，逐一校验账号和角色，再经屏障同时提交不同订单。16 个买家请求中恰好 1 个成功、15 个库存冲突，另 16 个只读请求均为 403。核对库中仅有原订单及胜出的订单，两单均属于 alice，库存为 0。
- TestReplaceRepository 手工向控制器注入假仓储，核对参数、调用次数和失败传递。无需数据库，未验证框架容器内替换。后续设计需区分直接构造和替换生成图中的提供者。

## 隔离与限制

每次运行在系统临时目录创建独立项目、模块缓存与三个独立文件库。每轮绑定随机回环端口，结束时停止子进程并验证端口可重新绑定。正常退出和断言失败时自动关闭连接并删除临时目录。强制终止后仅清理本次日志中对应的 nestix-t56- 随机目录，勿清理共享缓存或业务库。

固定账号和角色只用于测试。每次下单独立打开并关闭数据库，SQLite 串行处理写事务，锁等待上限 10 秒。结果不能外推到 PostgreSQL、MySQL、多实例吞吐或生产认证。当前仅验证单商品与单件扣减，未覆盖重复订单幂等、支付和分布式事务。

## 实测记录

2026-12-29，macOS arm64、Go 1.27.5。上述命令均通过。三轮并发共 96 次下单，3 次成功、45 次库存冲突、48 次拒绝，胜出 ID 分别为 parallel-16、parallel-10、parallel-0。三轮均核对订单归属、库存、错误响应及端口释放。Go 竞态测试连续 10 轮通过，关闭 CGO 的替身测试通过。

开发中曾在 orders 单独声明 Stock，同时从 products 导出具体类型。生成器正确报出 missing provider。改为由 products 导出 Stock 并在 orders 引用 products.Stock 后通过。仅凭 Go 结构匹配无法跨模块注入，建议在替换方案中保留精确的导出类型校验。
