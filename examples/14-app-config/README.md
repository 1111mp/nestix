# 14 · 应用配置（Configuration）

用户和订单两个接口要使用同一句问候语。你只需定义一个 Config，在根模块注册一次，两边的服务就能直接读取 Config.Greeting.Prefix。每个应用启动时加载一次，同一应用内共享同一个指针，请把它当作只读数据。

[逐步教程](../../docs/guides/app-config.md)

[settings/config.go](settings/config.go) · 把结构体放在独立的 settings 包，业务包就能直接引用它。Greeting 是分组，叶字段 Prefix 的 env 标签指定完整变量名，不会自动拼接分组名。变量缺失时使用 Hello，显式空值会被 required 拒绝。

[app.module.go](app.module.go) · 把 appconfig.ForRoot 放在根模块的 Imports 中，与两个业务模块并列。它负责读取和校验配置。两个业务包都不需要重新注册。

[users/module.go](users/module.go) · 关注 Service.Config 字段。它的类型是 *settings.Config，带有 inject 空标签。这里只登记业务服务和控制器，配置已由根模块提供。

[orders/module.go](orders/module.go) · 订单模块无需导入用户模块，也不用再次注册配置。两个模块分别在响应末尾标出来源，方便确认配置对两边都生效。

[main.go](main.go) · 全局前缀 /api 会加到每条路由前面。

## 直接运行

在仓库根目录执行。脚本在临时副本中启动 nestix dev，按 Ctrl+C 退出。已有匹配的开发环境也可以在示例目录直接执行 `nestix dev`。

~~~sh
python3 examples/run.py 14-app-config
~~~

另开终端执行下面的请求，默认使用 Hello。要复现教程的 Hola，先把本目录的 [.env.example](.env.example) 复制为同目录的 .env，再重新运行脚本。每次修改后重新运行，脚本会重新复制文件。

~~~sh
curl -i http://127.0.0.1:8080/api/users/Ada
# 200 "Hello, Ada! (users)"
curl -i http://127.0.0.1:8080/api/orders/Ada
# 200 "Hello, Ada! (orders)"
~~~

## 覆盖配置和验证失败

在第一个终端按 Ctrl+C，再执行下面的命令。重复两个请求，问候语都会变成 Hi，已有的 .env 文件不会改变。

~~~sh
HELLO_PREFIX=Hi python3 examples/run.py 14-app-config
~~~

再次停止，故意提供空值。

~~~sh
HELLO_PREFIX='' python3 examples/run.py 14-app-config
~~~

启动会在监听前失败，诊断包含 Greeting.Prefix 和 required。按 Ctrl+C 后去掉命令前的赋值重新启动即可恢复。修改 .env 后也要重启。删除练习用的 .env 并确保系统未设置 HELLO_PREFIX，两边会使用 Hello。

## 加载规则和文件位置

1. 默认先查系统环境。若设置了 App.SetConfigLookup，自定义函数替代系统查询。返回空字符串且存在时，仍以空字符串为准。
2. 未找到时，读取启动工作目录下的 .env。默认文件可以缺失，格式错误会阻止启动。
3. 仍未找到才使用字段 default，最后执行校验。不要把整个配置返回给客户端或写入日志。

要指定必需的文件，将根模块那一项改为 `appconfig.ForRoot[settings.Config](appconfig.WithEnvFile("config.env"))`。路径相对于启动目录，文件缺失会报错。容器只使用环境变量时可改为 `appconfig.ForRoot[settings.Config](appconfig.WithoutEnvFile())`。
