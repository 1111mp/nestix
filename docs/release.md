# Nestix 发布指南

日常向 dev 提交 PR，或由有权限的维护者直接推送。[PR checks](../.github/workflows/pr-checks.yml) 只检查目标为 dev 的非草稿 PR。纯 Markdown 变更检查文档，其他变更再跑 Linux 检查。涉及编译器、CLI、检查脚本或 PR 工作流的代码变更还会在 Windows 原生环境验证生成布局。合并、直推 dev 和同步 main 均不启动发布。

## 准备版本

在 dev 更新根目录 [Changelog.md](../Changelog.md)，新版本放在最上面。二级标题只写版本号，正文可使用三级标题。示例如下。

~~~markdown
## v0.1.2

### 修复
- 修复开发服务热更新时等待空闲连接的问题。
~~~

稳定版本使用 `vX.Y.Z`，各段不带多余前导零。CLI 从 Go 模块构建信息读取版本，无需手动改写本地演练使用的示例版本。核对版本尚未占用，审查变更、依赖和安装说明。

## 同步 main 并推送标签

确认 origin 指向 1111mp/nestix。在干净克隆中将示例版本替换为本次版本。同步时只允许快进，失败即停止。发布完成前保持 main 不变。

~~~sh
set -e
VERSION=v0.1.2
git fetch origin dev main
git switch main
git merge --ff-only origin/dev
test "$(git rev-parse HEAD)" = "$(git rev-parse origin/dev)"
git push --no-follow-tags origin main
git tag -a "$VERSION" -m "$VERSION"
git push --no-follow-tags origin "refs/tags/$VERSION"
~~~

## 自动检查与发布

[Release](../.github/workflows/release.yml) 自动发布只响应新建的版本标签。

1. 核对标签提交与远端 main HEAD 一致。精确匹配 Changelog 中唯一的版本标题，提取到下一个二级标题或文件末尾，缺失、重复或正文为空立即失败。
2. 执行文档和 Linux 检查、race、示例、安装演练、交叉编译及五平台原生回归（Linux amd64/arm64、macOS amd64/arm64、Windows amd64）。
3. 全部通过后，从公开 Go 代理安装实际标签版本，检查 CLI 版本，并比对公开模块与该提交打包的 Sum、GoModSum。
4. 发布作业再次核对 main 和标签，直接用该提交的版本正文创建 GitHub Release。只有该作业有仓库内容写权限。

推送标签后 Go 代理就可能缓存该版本，即使后续检查失败也不要覆盖或移动标签。网络或代理同步延迟可在 Actions 中重跑失败作业。已发布的正式版本不会重复创建。代码或说明需要修改时，准备新版本并重新发布。

### v0.3.0 原标签恢复

修复合入 dev 后，维护者在 Actions → Release → Run workflow 中选择 dev。手动入口只允许恢复 v0.3.0，固定检出 `6f09f6d10556e155f5e6a946bdbe2b6d9a6aa1d0`。仅分片调度和依赖准备脚本来自启动时的 dev 提交。源码、测试、工作流断言、安装演练与发布说明均取自原提交。开始时和发布前均要求 main 与标签仍指向该提交。不要重跑旧的标签工作流，旧运行仍使用原配置。

### 分片与复现

PR 的 Linux 检查分为 packages、layouts、nonlayout。Windows 分别检查布局 DI、其余布局和 CLI。发布回归复用 Linux 分组，另跑五个 race 分组、shop 与 try、示例、独立安装演练、交叉编译。原生平台矩阵与这些任务并行，公开安装等待所有任务成功。工作区示例在 PR 的 packages 和发布的 examples 中各跑一次。

~~~sh
bash scripts/linux_checks.sh
python3 -B scripts/go_checks.py --race layout-di
python3 -B tests/go_checks.py
~~~

分片只按顶层测试名筛选，未分类的编译器用例自动进入 other，其他包由 go list 发现。Go 构建缓存由工具链按输入校验，所有分片强制重新执行测试。不要共享临时安装的候选模块缓存或覆盖公开代理校验。

## 仓库保护

dev 的 PR 必过检查为 GitHub Actions 的 `Nestix required`。分支必过检查也会限制直推，需为有权直推的维护者配置例外。main 允许快进推送，无需依赖标签发布作业。建议禁止分支强推和删除，限制版本标签创建权限并禁止修改或删除已发布标签。只有受信任的维护者可以打标签，因为 GitHub 会执行标签所指提交里的工作流。

## 本地演练（可选）

以下固定使用 v0.1.0 测试安装流程，与正式发布版本无关。

使用干净的独立克隆运行。当前 x/mod 打包器要求 .git 为目录，关联工作树中的 .git 文件无法识别。需要 Git、Go 1.26.4+、Python 3.10+、Make、POSIX shell 和回环网络。先准备第三方依赖，校验数据库可能需要联网。CI 的 regression 作业也执行演练。

~~~sh
git status --short
git rev-parse HEAD
export GOWORK=off
go mod download
go mod tidy -diff
make check
make examples
bash scripts/linux_checks.sh rehearsal
sh scripts/cross_check.sh
~~~

rehearsal 分片从空模块缓存开始，独立执行 go mod download 和 go mod tidy -diff，补齐新项目所需的第三方测试依赖。不能依赖其他分片的缓存。随后执行原提交的 scripts/release_check.py。

演练使用 x/mod/zip 从 Git HEAD 生成模块，按 Go 规则排除嵌套模块。未提交的框架代码不会进入候选包。脚本与示例片段取自当前工作区，因此应保持工作区干净。安装和建项目仅从临时文件代理和已有的第三方模块下载缓存取包，使用新的 GOBIN 和 GOMODCACHE。只在演练进程内为本框架设置 GONOSUMDB。退出后清理临时目录，不修改全局 Go 配置。

- [ ] 核对日志中的 SHA。安装包与候选 zip 逐字节相同，保存 Candidate 行中的 Sum 和 GoModSum。
- [ ] 空目录执行指定版本安装，确认 nestix --version、nestix.yaml 和 go list -m 均为 v0.1.0，无替换，go mod verify 通过。
- [ ] 把 cliVersion 改成 v0.1.1 后构建退出码为 1，诊断列出三个版本，未创建 .nestix 和 bin。
- [ ] 恢复配置，创建 users，按指南接入根模块，测试和构建成功。只复制可执行文件到空目录，清空 PATH 后 GET /api/users/u1 返回 200 和 `{"id":"u1"}`，退出后端口可复用。随后检查独立示例。
- [ ] 看到每个示例各一行 `PASS independent`，最后一行应为 `PASS local rehearsal v0.1.0`。保存每例的校验值差异，确认没有无关依赖变化。

## 示例独立交付

8 个示例的 go.mod 和 nestix.yaml 均锁定 v0.1.0。[示例工作区](../examples/go.work) 使用当前源码。正式发布前，仓库不保存本地快照的 Nestix 校验值。

上面的发布脚本将每个示例复制到仓库外，跳过 bin 和 .nestix，临时使用回环随机端口。全程 `GOWORK=off`，拒绝 go.mod 中的任何 replace。核对副本中 go.mod 和 nestix.yaml 的版本，运行 tidy、二次 tidy -diff、verify、只读单测、CLI 测试和构建。脚本核对所选模块与二进制中的版本和校验值，再清空 PATH、禁用代理，验证 24 个 HTTP 响应和 8 次端口释放。演练不会改写仓库示例，也不能证明公共代理可用。

## 发布后手动复核（可选）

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

- [ ] 核对 Release 工作流 public 作业中同版本的 Sum、GoModSum，核对 CLI、项目和实际依赖版本。按[上手指南](guides/getting-started.md#显式接入-users)接入 users，再执行 nestix test、nestix build，单独启动 bin/shop 并验证上述 HTTP 响应。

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
