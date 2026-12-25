# gin-app

[English](README.md) · [上手指南](docs/getting-started.md) · [架构设计](docs/architecture/A07.md)

gin-app 是基于 Gin 和 Uber Fx 的 Go 框架。开发者用 Go 声明模块、服务和控制器，显式接入根模块。CLI 检查模块可见性，按注解生成 GET 路由和依赖装配。生成物集中在应用的 `.ginapp/` 下，由 Git 忽略。

新模块通过 `@Discover` 发现本包的 `@Provider` 和 `@Controller`，用 `inject:""` 标记依赖。旧模块继续显式注册，详见[迁移指南](docs/getting-started.md#从手写构造迁移)。

## 体验开发版

实验性 Windows PowerShell 流程见[上手指南](docs/getting-started.md)，原生验证进度见 [T08c](docs/architecture/T08c.md)。

准备 Go 1.26.4 或更高版本、Git、Make、zip、Python 3 和 POSIX shell，并允许本机回环连接。当前测试版本尚未发布。

要保留项目，在框架仓库执行 `make try`。项目位于 `~/ginapp-try/shop`，同级目录保存独立的 CLI 和模块缓存。新终端接续步骤见[上手指南](docs/getting-started.md)。

如需自动验收并在结束后清理测试项目，执行以下命令。

~~~sh
GOWORK=off go mod download
GOWORK=off go mod tidy -diff
make shop
~~~

脚本通过临时 Go 代理安装固定版本的 CLI，创建 shop，接入 users 和 orders，验证热更新、测试及独立二进制运行。退出后自动清理临时项目。手动开发流程见[上手指南](docs/getting-started.md)。

## 代码导航

| 目录 | 职责 |
| --- | --- |
| 根包、`route/` | 应用入口、模块声明、HTTP 契约 |
| `cmd/ginapp/`、`internal/cli/` | CLI 入口、脚手架和命令 |
| `internal/compiler/` | 模块图、诊断和代码生成 |
| `internal/runtime/`、`internal/adapter/gin/` | Fx 生命周期和 Gin 请求处理 |
| `internal/watcher/`、`internal/launch/` | 源码监听和进程转交 |
| `tests/` | 依赖边界和独立 shop 验收 |

运行 `make check` 检查静态问题、竞态、完整回归与依赖清单。运行 `make build` 将本地 CLI 编译到 `bin/ginapp`。创建项目需要安装带版本号的 CLI。

[旧应用模板](https://github.com/1111mp/gin-app/tree/template)保留在独立分支。测试迁移与回退步骤见 [T09](docs/architecture/T09.md)。
