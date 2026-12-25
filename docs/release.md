# v0.1.0 发布检查清单

当前只做本地演练。候选包通过后仍需完成原生验证，取得发布授权，再验证公开安装。每轮记录完整提交 SHA、Go 版本、目标平台、测试日志和模块校验值。

## 本地演练

在干净的候选提交上运行。需要 Git、Go 1.26.4+、Python 3.10+、Make、POSIX shell 和回环网络。先准备第三方依赖，校验数据库可能需要联网。CI 的 regression 作业也执行演练。

~~~sh
git status --short
git rev-parse HEAD
export GOWORK=off
go mod download
go mod tidy -diff
make check
make examples
python3 -B scripts/release_check.py
sh scripts/cross_check.sh
~~~

演练使用 x/mod/zip 从 Git HEAD 生成模块，按 Go 规则排除嵌套模块。未提交的框架代码不会进入候选包。脚本与示例片段取自当前工作区，因此应保持工作区干净。安装和建项目仅从临时文件代理和已有的第三方模块下载缓存取包，使用新的 GOBIN 和 GOMODCACHE。只在演练进程内为本框架设置 GONOSUMDB。退出后清理临时目录，不修改全局 Go 配置。

- [ ] 核对日志中的 SHA。安装包与候选 zip 逐字节相同，保存 Candidate 行中的 Sum 和 GoModSum。
- [ ] 空目录执行指定版本安装，确认 ginapp --version、ginapp.yaml 和 go list -m 均为 v0.1.0，无替换，go mod verify 通过。
- [ ] 把 cliVersion 改成 v0.1.1 后构建退出码为 1，诊断列出三个版本，未创建 .ginapp 和 bin。
- [ ] 恢复配置，创建 users，按指南接入根模块，测试和构建成功。只复制可执行文件到空目录，清空 PATH 后 GET /api/users/u1 返回 200 和 `{"id":"u1"}`，退出后端口可复用。最后一行应为 `PASS local rehearsal v0.1.0`。

## 发布前必须通过

- [ ] 在新克隆中从 01 目录直接运行 `GOWORK=auto go test ./...`，无需安装预览 CLI 或修改 go.mod。按示例索引运行 01 并核对 HTTP。检查显式注册删除后路由消失，对照[依赖和开销基线](reports/hello-world.md)复核产物。
- [ ] [八个示例](../examples/README.md) 使用本地预览 CLI 逐个通过 test、build、dev 和独立二进制 HTTP 验证，确认 07 增删改查及错误响应、08 跨模块查询，检查未提交生成物。示例预览版本与下述正式版本安装分开核对。
- [ ] 候选 SHA 的上述检查全部通过，审查依赖、许可证、变更说明、升级步骤及已知限制。核对版本没有被占用，冻结候选 SHA。任何变更都应重新验证。
- [ ] [五平台原生 CI](../.github/workflows/ci.yml) 在同一 SHA 上通过，留存日志。按 [T11](reports/T11.md)，Windows amd64 目前仅交叉编译通过，仍需原生验证 CLI、双监听、失败恢复、进程清理和 Delve。macOS Intel 与 Linux amd64 仍需原生调试通过。转译或模拟结果不能替代原生验证。
- [ ] 负责人确认以上证据并授权正式发布。只给已验证的提交打版本标签。本地演练不会创建标签、推送或发布。

## 正式发布后的公开验证

在仓库外用全新环境，使用公开 Go 模块代理和默认校验数据库，确保没有本地代理、私有模块例外、工作区或 replace。以下步骤仅在授权发布后执行。

~~~sh
export VERSION=v0.1.0
export GOWORK=off
export GOMODCACHE="$(pwd)/modcache"
export GOBIN="$(pwd)/tools"
export PATH="$GOBIN:$PATH"
go install "github.com/1111mp/gin-app/cmd/ginapp@$VERSION"
ginapp --version
go mod download -json "github.com/1111mp/gin-app@$VERSION"
ginapp new shop
cd shop
ginapp g module users
go list -m github.com/1111mp/gin-app
go mod verify
~~~

- [ ] 比对公开的 Sum、GoModSum 与相同 SHA 的演练记录，核对 CLI、项目和实际依赖版本。按[上手指南](guides/getting-started.md#显式接入-users)接入 users，再执行 ginapp test、ginapp build，单独启动 bin/shop 并验证上述 HTTP 响应。
- [ ] 保存公开安装日志及发布链接。若公开代理尚未同步，先核对标签和提交并等待同步。若内容或校验值异常，停止推广并调查，不覆盖已有标签，不关闭校验。需要修复时使用新的补丁版本并重新验收。
