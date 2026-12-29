# T53 增量与干净生成差分回归

基线为 `dev@12078b3`。在仓库根目录执行以下命令。需要 POSIX shell、Python 3.10+ 和项目要求的 Go 工具链。

~~~sh
python3 -B tests/dev_diff.py
~~~

脚本复用本地模块代理安装当前工作树的 CLI，使用独立模块缓存，消费项目没有本地 replace。完整的 `./tests/shop.sh` 也会运行同一序列。

## 对照方法

每种布局各保留一个运行中的 `nestix dev`，每次只做一次文件操作。将当前源码复制到新目录，排除整个 `.nestix`，在另一端口启动新进程。两端共享 Go 构建缓存，参考端没有 Nestix 快照。每步输出 `CHECK` 和 Go 命令记录，全部断言通过才输出 `MATCH`。

- 比较生成目录内所有文件的名称和字节，包括 overlay 和 modular 节点。两种布局各自对照。
- 诊断只替换临时目录根路径，保留文件、行列、提示、顺序和换行。失败时用新目录的 `nestix generate` 核对错误，要求没有发布 overlay，旧进程的产物和 HTTP 结果仍与上次成功时一致。
- 每次探测按顺序发送错误角色、错误参数、两次合法查询及额外路由请求，比较状态码、Content-Type 和响应体。额外检查 403、400、200、200、200 或删除后的 404，以及服务计数。
- 要求权限切换、跨包 DTO、业务方法体、作用域和删除后的权限切换均跳过包加载且只构建一次。重命名、删除、失败或警告后的恢复要求重新加载。

## 固定编辑序列

| 步骤 | 操作与期望 |
| --- | --- |
| 1–3 | 建立基线，权限从 staff 切到 admin，跨包请求参数从 id 切到 uid，旧值失效 |
| 4–5 | 服务响应前缀从 user 切到 member，单例切到请求作用域，两次查询计数从 1、2 变为 1、1 |
| 6–7 | 移除接口导出，核对 missing provider 和导出提示，恢复导出 |
| 8–9 | 写入连续逗号的 Roles 注解，核对格式错误，恢复权限 |
| 10–12 | 添加与方法同名的字段 Extra，核对两处 Go 位置。改为可注入的 Spare 并保留拼错的 injcet 标签，核对警告，再删除该字段 |
| 13–15 | 重命名额外路由文件，删除该文件，再将权限切回 staff，额外路由持续返回 404 |

覆盖默认 fsnotify 监听和顺序编辑。未模拟并发保存、进程崩溃或 Windows 文件事件。Go 命令记录用于确认是否重新加载包，不区分编译器内部各层缓存命中。

## 本地实测

macOS arm64、Go 1.27.5，single 和 modular 各 15 步均通过。每种布局 12 步成功、3 步按预期失败，5 步跳过包加载。每种布局对运行中的应用发送 75 次请求，对干净启动的应用发送 60 次请求。未观察到生成内容、诊断或 HTTP 差异。

相关编译器回归可单独复跑。

~~~sh
GOWORK=off go test -race -count=1 -timeout=5m -run '^Test(LayoutDecoratorHTTP|DynamicSnapshot|ImplicitMethodDelta|ModuleReorderAndFallback|LayoutScopes|LayoutBatchedScopes)$' ./internal/compiler
~~~
