# v0.1.0 发布检查清单

[候选变更说明与审查记录](reports/T22.md)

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
- [ ] 恢复配置，创建 users，按指南接入根模块，测试和构建成功。只复制可执行文件到空目录，清空 PATH 后 GET /api/users/u1 返回 200 和 `{"id":"u1"}`，退出后端口可复用。随后检查独立示例。
- [ ] 看到 01–08 各一行 `PASS independent`，最后一行应为 `PASS local rehearsal v0.1.0`。保存每例的版本差异，确认没有无关依赖变化。

## 示例独立交付

预览期的 `v0.0.0-t07` 没有公开发布。[示例工作区](../examples/go.work) 让仓库内的 `go test ./...` 使用当前源码。单模块的 `go mod tidy` 仍需能获取指定版本。单独复制目录或关闭工作区后，在没有本地预览包的新环境中，直接整理依赖、测试或构建都会受阻。仓库联调请按[预览指南](../examples/README.md)操作。

上面的发布脚本将每个示例复制到仓库外，跳过 bin 和 .ginapp，临时使用回环随机端口。全程 `GOWORK=off`，拒绝 go.mod 中的任何 replace。在副本中同步切换 go.mod 和 ginapp.yaml，运行 tidy、二次 tidy -diff、verify、只读单测、CLI 测试和构建。脚本核对所选模块与二进制中的版本和校验值，再清空 PATH、禁用代理，验证 24 个 HTTP 响应和 8 次端口释放。演练不会改写仓库示例，也不能证明公共代理可用。

## 发布前必须通过

- [ ] 在新克隆中从 01 目录直接运行 `GOWORK=auto go test ./...`，无需安装预览 CLI 或修改 go.mod。按示例索引运行 01 并核对 HTTP。检查显式注册删除后路由消失，对照[依赖和开销基线](reports/hello-world.md)复核产物。
- [ ] [八个示例](../examples/README.md) 使用本地预览 CLI 逐个通过 test、build、dev 和独立二进制 HTTP 验证，确认 07 增删改查及错误响应、08 跨模块查询，检查未提交生成物。示例预览版本与下述正式版本安装分开核对。
- [ ] 候选 SHA 的上述检查全部通过，审查依赖、许可证、变更说明、升级步骤及已知限制。核对版本没有被占用，冻结候选 SHA。任何变更都应重新验证。
- [ ] [五平台原生 CI](../.github/workflows/ci.yml) 在同一 SHA 上通过，留存日志。按 [T21](reports/T21.md)，Windows amd64 目前仅交叉编译通过，仍需原生验证 CLI、双监听、失败恢复、进程清理和 Delve。macOS Intel 与 Linux amd64 仍需原生调试通过。转译或模拟结果不能替代原生验证。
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

### 正式切换示例

公开包校验通过后，从同一 SHA 将 01–08 目录分别复制到仓库外，沿用上面的公开安装环境。在每个干净副本内执行以下命令。不要复制 go.work、生成目录或本地代理缓存。

~~~sh
set -e
test "$(go env GOWORK)" = off
go mod edit -require="github.com/1111mp/gin-app@$VERSION"
printf 'cliVersion: %s\n' "$VERSION" > ginapp.yaml
go mod tidy
go mod tidy -diff
go mod verify
go list -mod=readonly -m -json github.com/1111mp/gin-app
go test -mod=readonly -count=1 ./...
ginapp test
ginapp build
~~~

- [ ] 确认 go.mod 无 replace，所选版本及 Sum 与公开包一致。按各 README 启动二进制并检查 HTTP，逐个退出后再启动下一个。审查 go.mod、ginapp.yaml 和 Go 生成的 go.sum 差异。不要把本地演练校验值手填到交付包。
- [ ] 交付通过验证的独立副本。若要回写仓库，另起提交同步更新预览脚本的版本断言、工作区和示例指南，复跑两套验证。不要移动已发布标签。
- [ ] 保存公开安装日志及发布链接。若公开代理尚未同步，先核对标签和提交并等待同步。若内容或校验值异常，停止推广并调查，不覆盖已有标签，不关闭校验。需要修复时使用新的补丁版本并重新验收。
