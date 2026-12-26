# Nestix

[English](README.md) · [旧预览版更名迁移](docs/guides/getting-started.md#从旧预览版迁移到-nestix) · [上手指南](docs/guides/getting-started.md) · [入门示例](examples/README.md) · [架构设计](docs/architecture/A07.md) · [发布检查清单](docs/release.md)

Nestix 是基于 Gin 和 Uber Fx 的 Go 框架。开发者用 Go 声明模块、服务和控制器，显式接入根模块。CLI 检查模块可见性，按注解生成 GET、POST、PUT、DELETE 路由和依赖装配。生成物集中在应用的 `.nestix/` 下，由 Git 忽略。

可以在 `Module` 中显式列出类型或构造函数。脚手架生成的业务模块使用 `@Discover` 发现本包组件，用 `inject:""` 标记依赖。详见[迁移指南](docs/guides/getting-started.md#从手写构造迁移)。

## 跑通第一个 API

当前开发版**尚未发布**。macOS 或 Linux 需 Go 1.26.4+、Make、Python 3 和 POSIX shell。进入框架仓库根目录，选择一条路径。

- **自己写接口**。首次执行下列命令，再按[上手指南接入 users](docs/guides/getting-started.md#显式接入-users)，运行 `nestix dev`。

~~~sh
make try
cd "$HOME/nestix-try/shop"
. ../activate
nestix g module users
~~~

- **按顺序学习[八个独立示例](examples/README.md)**，从第一个接口到内存 CRUD。无需安装 CLI，先运行 `(cd examples/01-hello-world && go test ./...)`。执行 `make examples` 可验证全部示例的 HTTP 行为。
- **直接运行[双模块商城](examples/08-shop/README.md)**，看 orders 如何注入 users 导出的接口。若只需自动回归，在仓库根目录依次运行 `GOWORK=off go mod download` 和 `make shop`，另需 Git、zip 和本机回环网络。退出后脚本会清理临时项目。

`make try` 在新目录中安装带版本号的 CLI 并创建项目，请保留同级工具和缓存。正式版本发布后再使用[固定版本安装流程](docs/guides/getting-started.md#从已发布版本安装和创建)。

[平台验证进度](docs/reports/T11.md) · Windows amd64 仅交叉编译通过，[PowerShell 步骤](docs/guides/getting-started.md#windows-powershell-本地体验实验性)仍属实验性。Intel Mac 和 Linux amd64 的原生 Delve 调试待验证。

## 代码导航

| 目录 | 职责 |
| --- | --- |
| 根包、`route/` | 应用入口、模块声明、HTTP 契约 |
| `cmd/nestix/`、`internal/cli/` | CLI 入口、脚手架和命令 |
| `internal/compiler/` | 模块图、诊断和代码生成 |
| `internal/runtime/`、`internal/adapter/gin/` | Fx 生命周期和 Gin 请求处理 |
| `internal/watcher/`、`internal/launch/` | 源码监听和进程转交 |
| `examples/` | 八个独立 Go 模块 |
| `tests/` | 依赖边界和集成验收 |

运行 `make check` 检查静态问题、竞态、完整回归与依赖清单。运行 `make build` 将本地 CLI 编译到 `bin/nestix`。创建项目需要安装带版本号的 CLI。

[旧应用模板](https://github.com/1111mp/nestix/tree/template)保留在独立分支。测试迁移与回退步骤见 [T09](docs/reports/T09.md)。
