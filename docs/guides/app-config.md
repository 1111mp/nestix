# 应用配置

从 v0.2.0 起，应用可以在 Provider 中读取环境变量。每次启动创建一份配置，同一模块的服务和 Guard 可直接注入它。跨模块共享时按现有规则导出接口。CLI 仍只读取 [nestix.yaml](configuration.md)。

## 声明配置

在业务模块中声明结构体和构造函数，把 NewSettings 放入模块的 Providers。配置读取函数 `appconfig.Lookup` 由当前 App 提供，放在显式 Provider 的第一个参数，其他参数仍按模块依赖解析。无需额外注册 Lookup。

~~~go
import "github.com/1111mp/nestix/appconfig"

type Settings struct {
    Token string `env:"ORDERS_TOKEN" validate:"required"`
    Port  int    `env:"ORDERS_BACKEND_PORT" default:"8080" validate:"min=1,max=65535"`
    Debug bool   `env:"ORDERS_DEBUG" default:"false"`
}

func NewSettings(lookup appconfig.Lookup) (*Settings, error) {
    return appconfig.Load[Settings](lookup)
}
~~~

- 只读取显式声明 env 的顶层导出字段。支持字符串、布尔、有符号和无符号十进制整数。无标签和 `env:"-"` 跳过读取。整数按字段位宽检查溢出。
- 键缺失时使用 default，再缺失则保留零值。显式空字符串会覆盖默认值。空字符串可用于普通字符串字段，无法转换成数字或布尔值。
- 赋值后用 validator 的 validate 标签校验整个结构体。required 拒绝零值，包括 false 和 0。端口范围由字段标签声明，上例配置的是后端服务端口，HTTP 监听地址仍由 App.Listen 指定。
- 读取和校验发生在启动时。失败时 Load 返回 nil 和只含字段名、原因的错误，App.Listen 仅显示配置诊断，可通过 errors.As 追溯 *appconfig.Error。请直接返回该错误，避免自行记录密钥或整个配置。更改环境变量后重新启动应用。

## 测试独立配置

默认使用 os.LookupEnv。在 Listen 前可用下列方式替换当前应用的读取函数。自定义函数返回缺失时直接走字段默认值，不会继续读取进程环境。传入 nil 可恢复默认读取方式。

~~~go
app := nestix.New(AppModule)
values := map[string]string{"ORDERS_TOKEN": "test-only"}
app.SetConfigLookup(func(key string) (string, bool) {
    value, ok := values[key]
    return value, ok
})
~~~

[示例 04](../../examples/04-dependency-injection/README.md) 演示本地运行和显式空值导致的启动失败。

## 与 [NestJS Configuration](https://docs.nestjs.com/techniques/configuration) 对照

Nestix 通过构造函数注入类型化配置。示例 04 中执行 `NESTIX_EXAMPLE_PREFIX='' nestix dev`（macOS 或 Linux）会触发 required。删除该环境变量再启动可恢复默认值。修改 CLI 配置不会修复业务环境变量。

返回[请求生命周期](request-lifecycle.md) · [应用开发指南](README.md)

---

[指南目录](README.md) · [上一篇 · 控制器、Provider 与模块](components.md) · [下一篇 · HTTP 中间件](middleware.md)
