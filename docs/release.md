# Nestix 发布检查清单

以下安装演练沿用 v0.1.0 的固定样例版本，不代表发布目标。候选包通过后仍需完成原生验证，取得发布授权，再验证公开安装。每轮记录完整提交 SHA、Go 版本、目标平台、测试日志和模块校验值。

## 分支与合并检查

日常从最新 dev 分出 feat/*、fix/* 或 ci/*，通过 PR 使用 Squash and merge 合回 dev。准备发布时另开指向 dev 的 PR，包含本轮变更说明及版本准备。Squash 合并时将提交标题设为 `chore(release): vX.Y.Z`，允许 GitHub 追加 PR 编号，如 `chore(release): v0.1.1 (#12)`。从此时到发布结束暂停合入 dev，确保 main 和 dev 最终指向同一提交。dev 到 main 只做普通快进推送，不开发布 PR，无需回合 dev。

| 工作流 | 触发条件 | 分支保护必过检查 |
| --- | --- | --- |
| [PR checks](../.github/workflows/pr-checks.yml) | 目标为 dev 的非草稿 PR | dev 选择 GitHub Actions 的 `Nestix required` |
| [Release checks](../.github/workflows/release-checks.yml) | dev 收到 push 后识别发布标题，快进后手动选择 main | main 选择 GitHub Actions 的 `Nestix release required` |

- 两个工作流均使用只读权限，均不响应标签推送。同一 PR 或同一事件和分支的新运行取消旧运行。PR 转回草稿时取消，转为可审查时启动。
- 日常 PR 按整个 PR 与公共祖先的差异分类。仅 Markdown 变更检查文档编码、冲突标记、围栏及本地链接。其他变更或无法确认范围时，额外在 Linux 执行 gofmt、go vet、框架和示例单测及 CI 策略测试。
- dev 的普通提交只运行来源识别，跳过的汇总作业使用备用名称。仅精确匹配上述发布标题且来源校验通过时才运行完整验证并生成 `Nestix release required`。main 的手动复验使用 `Nestix main recheck`。手动运行无法满足 [GitHub 分支必过检查](https://docs.github.com/en/pull-requests/how-tos/merge-and-close-pull-requests/troubleshooting-required-status-checks#checks-from-some-workflow-jobs-are-not-evaluated)，不要手动选择 dev。
- 两次发布检查均执行全部日常检查、race、示例与安装演练、交叉编译和五平台原生回归。开始和结束时检查仓库、分支、发布标题和最新 dev SHA。dev 必须包含 main 的全部历史，main 复验要求两者 SHA 相同。失败、取消、异常跳过都不能放行。

dev 保持 PR 和同步要求。main 允许发布负责人在必过检查成功后直接快进，限制可推送身份。两条分支均禁止强推、删除和绕过检查。必过检查本身不限制推送来源，仍需审查工作流与发布脚本、保护发布凭据、限制 v* 标签创建权限并禁止修改或删除已发布标签。

## 快进与最终提交复验

使用干净的独立克隆，确认 origin 指向 1111mp/nestix，Git 和 GitHub CLI 已登录，默认分支已注册并启用 release-checks.yml。以下命令分阶段执行，每阶段失败立即停止。先同步 dev，核对发布标题、版本和 SHA，查找本次 push 自动启动的完整验证。如果版本说明已在 dev 上，修复 PR 可直接用相同的发布标题 Squash，无需再次修改版本文件。必须使用新 SHA 对应的运行。

~~~sh
set -e
git switch dev
git pull --ff-only origin dev
git log -1 --format='%H %s'
gh run list --repo 1111mp/nestix --workflow release-checks.yml --branch dev --event push --commit "$(git rev-parse HEAD)"
~~~

记录运行链接和编号。成功后将 DEV_RUN_ID 替换为该次数字编号。仅在获准同步后执行。脚本核对干净 dev、工作流路径和 ID、运行来源、事件、SHA、结论和必过作业，并在提交检查汇总中核对同一 GitHub Actions 作业的 ID、名称和成功结论。若汇总缺失，停止并核查，不能用手动验证代替。脚本检查远端 dev 及 main 祖先关系，只将验证过的完整 SHA 普通推送到指定仓库的 main，随即复查两分支。若检查或推送失败，核对远端状态，禁止强推或关闭保护。两分支之间没有原子锁，若 dev 在推送期间变化，main 可能已前进，必须暂停发布并重新验证新候选。

~~~sh
set -e
python3 -B scripts/release_check.py --promote-dev DEV_RUN_ID
git switch main
git pull --ff-only origin main
test "$(git rev-parse HEAD)" = "$(git rev-parse dev)"
gh workflow run release-checks.yml --ref main --repo 1111mp/nestix
~~~

main 复验成功后，在干净 main 上将两个编号分别替换为本轮 dev 和 main 的运行编号。只读预检要求dev 的 push 与 main 的 workflow_dispatch 均成功，且两次运行和远端两个分支都对应当前 SHA。任何分支移动都要停止并重新核验。

~~~sh
python3 -B scripts/release_check.py --verify-main DEV_RUN_ID MAIN_RUN_ID
~~~

完成下文所有发布前检查并取得正式发布授权后，按实际版本替换示例 v0.1.1。核对版本未占用，重新执行预检，锁定输出的 SHA 和版本，再打标签并创建 GitHub Release。

~~~sh
set -e
VERSION=v0.1.1
SHA=$(git rev-parse HEAD)
test "$(python3 -B scripts/release_check.py --verify-main DEV_RUN_ID MAIN_RUN_ID)" = "Verified main $SHA $VERSION"
git tag -a "$VERSION" "$SHA" -m "$VERSION"
git push --no-follow-tags origin "refs/tags/$VERSION"
gh release create "$VERSION" --repo 1111mp/nestix --verify-tag --title "$VERSION" --generate-notes
~~~

## 本地演练

使用干净的独立克隆运行。当前 x/mod 打包器要求 .git 为目录，关联工作树中的 .git 文件无法识别。需要 Git、Go 1.26.4+、Python 3.10+、Make、POSIX shell 和回环网络。先准备第三方依赖，校验数据库可能需要联网。CI 的 regression 作业也执行演练。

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
- [ ] 空目录执行指定版本安装，确认 nestix --version、nestix.yaml 和 go list -m 均为 v0.1.0，无替换，go mod verify 通过。
- [ ] 把 cliVersion 改成 v0.1.1 后构建退出码为 1，诊断列出三个版本，未创建 .nestix 和 bin。
- [ ] 恢复配置，创建 users，按指南接入根模块，测试和构建成功。只复制可执行文件到空目录，清空 PATH 后 GET /api/users/u1 返回 200 和 `{"id":"u1"}`，退出后端口可复用。随后检查独立示例。
- [ ] 看到 01–08 各一行 `PASS independent`，最后一行应为 `PASS local rehearsal v0.1.0`。保存每例的校验值差异，确认没有无关依赖变化。

## 示例独立交付

8 个示例的 go.mod 和 nestix.yaml 均锁定 v0.1.0。[示例工作区](../examples/go.work) 使用当前源码。正式发布前，仓库不保存本地快照的 Nestix 校验值。

上面的发布脚本将每个示例复制到仓库外，跳过 bin 和 .nestix，临时使用回环随机端口。全程 `GOWORK=off`，拒绝 go.mod 中的任何 replace。核对副本中 go.mod 和 nestix.yaml 的版本，运行 tidy、二次 tidy -diff、verify、只读单测、CLI 测试和构建。脚本核对所选模块与二进制中的版本和校验值，再清空 PATH、禁用代理，验证 24 个 HTTP 响应和 8 次端口释放。演练不会改写仓库示例，也不能证明公共代理可用。

## 发布前必须通过

- [ ] 在新克隆中从 01 目录直接运行 `GOWORK=auto go test ./...`，无需安装预览 CLI 或修改 go.mod。按示例索引运行 01 并核对 HTTP。检查显式注册删除后路由消失，复核独立产物的启动和 HTTP 响应。
- [ ] [八个示例](../examples/README.md) 使用本地预览 CLI 逐个直接运行 `nestix dev` 并验证 HTTP 响应，停止服务后再分别验证测试、构建和独立程序的 HTTP 响应，确认 07 增删改查及错误响应、08 跨模块查询，检查未提交生成物。示例预览版本与下述正式版本安装分开核对。
- [ ] 候选 SHA 的上述检查全部通过，审查依赖、许可证、变更说明、首次安装步骤及已知限制。核对版本没有被占用，冻结候选 SHA。任何变更都应重新验证。
- [ ] [五平台原生 CI](../.github/workflows/release-checks.yml) 在同一 SHA 上通过，留存日志。在 Windows amd64 验证 CLI、双监听、失败恢复、进程清理和 Delve，并在 macOS Intel 与 Linux amd64 验证原生调试。转译或模拟结果不能替代原生验证。
- [ ] 负责人确认以上证据并授权正式发布。只给已验证的提交打版本标签。本地演练不会创建标签、推送或发布。

## 正式发布后的公开验证

在仓库外用全新环境，使用公开 Go 模块代理和默认校验数据库，确保没有本地代理、私有模块例外、工作区或 replace。以下步骤仅在授权发布后执行。

~~~sh
export VERSION=v0.1.0
export GOWORK=off
export GOMODCACHE="$(pwd)/modcache"
export GOBIN="$(pwd)/tools"
export PATH="$GOBIN:$PATH"
go install "github.com/1111mp/nestix/cmd/nestix@$VERSION"
nestix --version
go mod download -json "github.com/1111mp/nestix@$VERSION"
nestix new shop
cd shop
nestix g module users
go list -m github.com/1111mp/nestix
go mod verify
~~~

- [ ] 比对公开的 Sum、GoModSum 与相同 SHA 的演练记录，核对 CLI、项目和实际依赖版本。按[上手指南](guides/getting-started.md#显式接入-users)接入 users，再执行 nestix test、nestix build，单独启动 bin/shop 并验证上述 HTTP 响应。

### 正式切换示例

公开包校验通过后，从同一 SHA 将 01–08 目录分别复制到仓库外，沿用上面的公开安装环境。在每个干净副本内执行以下命令。不要复制 go.work、生成目录或本地代理缓存。

~~~sh
set -e
test "$(go env GOWORK)" = off
go mod edit -require="github.com/1111mp/nestix@$VERSION"
printf 'cliVersion: %s\n' "$VERSION" > nestix.yaml
go mod tidy
go mod tidy -diff
go mod verify
go list -mod=readonly -m -json github.com/1111mp/nestix
go test -mod=readonly -count=1 ./...
nestix test
nestix build
~~~

- [ ] 确认 go.mod 无 replace，所选版本及 Sum 与公开包一致。按各 README 启动二进制并检查 HTTP，逐个退出后再启动下一个。审查 go.mod、nestix.yaml 和 Go 生成的 go.sum 差异。不要把本地演练校验值手填到交付包。
- [ ] 交付通过验证的独立副本。若要回写仓库，另起提交同步更新预览脚本的版本断言、工作区和示例指南，复跑两套验证。不要移动已发布标签。
- [ ] 保存公开安装日志及发布链接。若公开代理尚未同步，先核对标签和提交并等待同步。若内容或校验值异常，停止推广并调查，不覆盖已有标签，不关闭校验。需要修复时使用新的补丁版本并重新验收。

## 开发日志回归

- [ ] 验证首次启动、普通保存、清空路由和失败恢复。检查禁色输出和业务日志透传。
- [ ] 升级 Gin 或 Go 后复测默认 debug、HTML 热加载、自定义回调、其他引擎及显式模式。默认开发日志不得泄露重定向路径参数或查询串。显式 debug 和自定义回调可能输出原始 URL。
