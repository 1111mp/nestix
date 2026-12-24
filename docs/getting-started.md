# 用 gin-app 创建第一个 API

## 本地体验未发布版本

Windows 用户可跳到下方 PowerShell 流程。macOS 和 Linux 准备 Go 1.26.4 或更高版本、Make、Python 3 和 POSIX shell。首次下载第三方依赖可能需要联网。已验证 macOS arm64、Go 1.27.5。

在框架仓库根目录运行一次。

~~~sh
make try
~~~

默认创建 `~/ginapp-try/shop`。本地代理使用当前框架源码快照安装 v0.0.0-t07，CLI 和模块缓存放在 shop 外。项目不使用 replace，不依赖框架仓库路径。请保留整个体验目录。已有目录（包括符号链接）会被拒绝，安装失败也不会自动删除已写入的文件。如需体验更新后的框架，指定仓库外的新路径，例如 `make try TRY_DIR="$HOME/ginapp-try-2"`。

每次打开新终端先执行下面两行。若指定了其他目录，按命令输出调整路径。环境设置只影响当前终端及其子进程，关闭终端即可退出，不改全局 Go 配置。

~~~sh
cd "$HOME/ginapp-try/shop"
. ../activate
~~~

首次进入时执行 `ginapp g module users`，然后跳到[显式接入 users](#显式接入-users)。已生成模块可直接继续编辑。若只想跑一次自动验收，可在框架仓库执行 `make shop`，它使用临时目录，另需 Git、zip、第三方模块下载缓存和本机回环网络。

## Windows PowerShell 本地体验（实验性）

准备 Go 1.26.4+ 和 Python 3.10+，在框架仓库根目录打开 PowerShell。无需 WSL、Make 或系统 zip。以下命令尚待 Windows 原生实测，详见 [T08c](architecture/T08c.md)。

~~~powershell
$root = Join-Path $HOME 'ginapp-windows-try'
python -B .\scripts\platform_check.py --create "$root"
if ($LASTEXITCODE -ne 0) { throw '创建失败，请检查输出，已有目录不会被覆盖' }
~~~

新终端从这里继续。已有项目请保留整个体验目录，换框架快照时使用新目录。

~~~powershell
$root = Join-Path $HOME 'ginapp-windows-try'
$env:GOWORK = 'off'
$env:GOMODCACHE = Join-Path $root 'cache'
$env:Path = (Join-Path $root 'tools') + ';' + $env:Path
Set-Location (Join-Path $root 'shop')
ginapp g module users  # 只在第一次执行
~~~

按下文接入 users，保存为 UTF-8，然后逐条执行。每次启动后用第二个终端运行 `Invoke-RestMethod http://127.0.0.1:8080/api/users/u1`，应返回 id 为 u1。按 Ctrl+C 退出后再启动下一项。

~~~powershell
ginapp dev
ginapp test
ginapp build
.\bin\shop.exe
go run .
~~~

Windows 的 dev 由 CLI 转发 HTTP 到本机临时端口，标准输入用于退出通知，应用看到的连接对端为回环地址。生产二进制和兼容入口直接监听。替换正在运行的 exe 前请先停止它。

## 从已发布版本安装和创建

手动操作时，在框架仓库外打开一个空目录。使用可访问该版本的 Go 模块代理，把环境变量 VERSION 设为代理中已有的精确版本。项目要求 Go 1.26.4 或更高版本。

~~~sh
export GOWORK=off
export GOBIN="$(pwd)/tools"
export PATH="$GOBIN:$PATH"
go install "github.com/1111mp/gin-app/cmd/ginapp@${VERSION:?请先设置固定版本}"
ginapp new shop
cd shop
ginapp g module users
~~~

在项目外也能用 `ginapp --help` 查看命令，或用 `ginapp help g module`、`ginapp dev --help` 查看具体用法。查看帮助不会生成文件或启动应用。

`new` 以目录名作为 Go 模块路径，写入 main.go、app.module.go、ginapp.yaml、.gitignore、go.mod 和 go.sum。若使用自有模块路径，先运行 `go mod edit -module=example.com/shop`，同步调整下文的导入路径。CLI、ginapp.yaml 的 cliVersion 和 go.mod 最终选中的框架版本须一致。

`g module users` 创建 internal/users 下的 module.go、service.go、controller.go 和 controller_test.go。名称以小写英文字母开头，后续可用小写字母、数字和下划线，避开 Go 关键字和保留目录。项目或模块目录已存在时命令会退出，保留手写修改。示例数据仅在内存中。

## 显式接入 users

将 app.module.go 改为以下内容。未导入的模块不会注册路由。

~~~go
package main

import (
    "github.com/1111mp/gin-app"
    "shop/internal/users"
)

var AppModule = ginapp.Module{
    Imports: []ginapp.Module{users.Module},
}
~~~

~~~sh
gofmt -w app.module.go
go test ./...
go build ./...
ginapp dev
~~~

另开终端测试。main.go 中的全局前缀 /api、控制器的 @Controller /users 和方法的 @GET /:id 共同决定请求路径。

~~~sh
curl -i http://localhost:8080/api/users/u1       # 200 {"id":"u1"}
curl -i http://localhost:8080/api/users/missing  # 404 {"code":"USER_NOT_FOUND"}
curl -i http://localhost:8080/users/u1           # 404
~~~

将 `internal/users/controller.go` 的 `@Controller /users` 改为 `@Controller /members`，保存并等终端显示下一次 `dev: serving`。此时 `curl -i http://localhost:8080/api/members/u1` 应返回 200，原路径返回 404。改回 /users 再保存，确认原路径恢复。

写错注解、编译失败、新进程启动失败或等待就绪超时时，旧服务继续响应。看到 `still serving` 后修复并保存即可重试。首次启动失败时没有旧服务，终端显示 `not listening`。默认等待新进程就绪 32 秒，可用 `ginapp dev --ready-timeout=10s` 调整。开发模式仅使用 fsnotify，连续保存合并 150 ms。监听失败会报错并停止服务，修复目录权限、系统监听额度等问题后重新启动。按 Ctrl+C 停止。

开发模式下新旧进程会短暂并存。Unix 上地址不变时复用监听端口，新进程完成启动钩子并取得监听套接字后，旧进程才开始退出。启动钩子涉及独占资源或后台任务时要考虑重叠运行。就绪后发生的业务错误或崩溃不会触发回滚。详见 [T08b](architecture/T06.md#t08b-就绪保护)。

要让 orders 使用 users，参考 [orders 示例](../tests/shop/internal/orders)。在 orders.Module 的 Imports 中直接导入 users.Module，以 users.Lookup 作为构造参数，再把 orders.Module 加到根模块。示例使用 shop.test/store，复制时按自己的 go.mod 修改路径。只有 users.Module 显式导出的接口可跨模块注入。

## 测试与交付

~~~sh
ginapp test
ginapp build
./bin/shop
~~~

dev、test 和 build 都先检查版本并生成装配，可独立从干净检出运行。`ginapp generate` 可单独校验和生成。原生 Go 测试和编译只检查普通源码，CI 应运行上述 CLI 测试、构建并对产物发起 HTTP 请求。部署只需复制 bin/shop。提交源码、测试、go.mod、go.sum、ginapp.yaml 和 .gitignore，忽略 /.ginapp/ 与 /bin/。可删除 .ginapp 后重新生成。

`go run .` 兼容启动需要 PATH 中有同版 CLI，init 和 main 可能执行两次。入口只声明配置，将资源初始化和清理放入应用生命周期。不要用原生 `go build .` 交付启动器。
