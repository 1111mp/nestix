# A07 产品与架构评审稿 v0.2

2026-12-23 · v0.1 已经 Forge 评审，修订方案待独立样例验证 · 补充 A07.md，原实验计划保留。以下 API 与命令均为设计目标。

## 已确认的体验与验证边界

应用作者维护 main.go，通过注解声明路由。生成物集中、默认不入 Git。CLI 负责开发、测试和生产构建，生产只交付二进制。go run . 是兼容路径。

macOS 原型验证了跨包传递 c.Get 可推断私有 DTO，构造函数可初始化私有字段。手写入口搭配 overlay 的实验依赖 CLI 和二次编译。以上实验没有验证下述模块 API、独立安装或跨平台交付。overlay 仍为候选。

## A07.1 框架维护者视角

建议首版单仓单 Go module，根包名 nestix。只承诺根包和 route 的业务 API。

| 位置 | 职责与依赖边界 |
|---|---|
| 根包 | New、模块声明、启动与停止。组合内部运行时，不公开 Fx 或 Gin 类型 |
| route | 请求适配、错误契约与生成代码使用的 Of。不得反向导入根包 |
| internal/runtime、internal/adapter/gin | Fx 作用域与生命周期、Gin 路由绑定。依赖底层契约，禁止导入根包和 CLI |
| cmd/nestix、internal/cli | 参数、版本检查、组织生成和 Go 命令 |
| internal/compiler、internal/watcher | 源码分析、生成、变更监听。仅工具侧使用 |
| templates、examples、tests、docs | 脚手架、独立应用、端到端用例、设计与使用说明 |

生成代码位于消费方，只能使用框架公开包。Of 等生成接口需版本检查。若单模块引入工具依赖影响消费方，依据独立项目依赖清单再决定拆分。首版不引入 ORM、消息队列或多适配器。

## A07.2 新建业务应用

~~~text
shop/
  main.go                 启动参数与错误处理
  app.module.go           根模块
  internal/users/         module.go、controller.go、service.go、controller_test.go
  internal/orders/        按需增加，依赖 users.Lookup
  go.mod、go.sum、.gitignore、nestix.yaml
  .nestix/generated/      装配与路由
  .nestix/cache/          临时构建数据
  bin/                    生产产物
~~~

脚手架创建的源码归开发者维护，重复执行遇到同名文件须报告冲突，不能覆盖。提交源码、测试、依赖和记录 CLI 版本的配置。忽略 /.nestix/ 与 /bin/。业务包不引用生成包。删除 .nestix 后能恢复。

## A07.4 从入口到接口

建议显式选择模块和构造函数，模块内自动发现已声明控制器的方法。示例省略包声明与导入。

~~~go
// main.go
func main() {
    app := nestix.New(AppModule)
    app.SetGlobalPrefix("/api")
    if err := app.Listen(":8080"); err != nil {
        log.Fatal(err)
    }
}

// app.module.go
var AppModule = nestix.Module{
    Imports: []nestix.Module{users.Module, orders.Module},
}
~~~

~~~go
// internal/users/module.go
var Module = nestix.Module{
    Providers: []any{NewService},
    Controllers: []any{NewController},
    Exports: []any{nestix.Export[Lookup]()},
}

// internal/users/controller.go
// @Controller /users
type Controller struct{ svc *service }

func NewController(s *service) *Controller { return &Controller{svc: s} }

type getInput struct {
    ID string `uri:"id" binding:"required"`
}

// @GET /:id
func (c *Controller) Get(ctx context.Context, in getInput) (User, error) {
    u, err := c.svc.Get(ctx, in.ID)
    if errors.Is(err, ErrNotFound) {
        return User{}, &route.Error{Status: 404, Code: "USER_NOT_FOUND"}
    }
    return u, err
}
~~~

NewService 返回 *service，满足 Lookup。orders 显式导入 users.Module，通过构造函数接收 users.Lookup。未导出的服务仅模块内可注入。根和 orders 同时导入 users 时应只初始化一次。下列约束用于首版验证。

**模块身份。** 生成器用 go/types 从 New 的实参追踪到包级 Module 字面量声明，以完整导入路径和变量名去重，不从运行时结构体值反推身份。Imports 只接受直接声明引用。动态工厂、变量复制和运行时修改不受支持，无法静态确认时报告文件、行号和直接引用示例。

**服务可见性。** Export[Lookup]() 暂为候选。每个导出接口须有唯一的本模块实现。消费者只能注入本地服务和直接导入模块显式导出的接口，不传递导出。生成前按模块解析构造参数，将接口引用指向实际提供者，检查缺失、歧义和依赖环。失败时列出依赖链及源码位置，禁止进入 Fx 启动阶段。Go 已拒绝的初始化环保留原始编译诊断。

首轮原型的私有服务与接口桥接曾触发栈溢出。具名多返回值构造方案只证明了部分循环可诊断。须验证内部和外部拿到同一实例、其他模块无法越权注入，再选定 Fx 实现。

生成器取得已构造的 *users.Controller 后向 route.Of 传 c.Get，不直接访问 svc 或命名 getInput。按全局前缀、控制器路径和方法路径组合。未导入模块不注册。重复注册指出双方文件和行号。启动失败返回错误并释放已启动资源，停止时按依赖逆序释放。

## A07.3 / A07.5 开发与交付契约

1. 固定版本安装 CLI，执行 nestix new shop，进入项目后用 nestix g module users 创建骨架。通过根模块显式接入。首版不要求自动改写已有 Go 文件。
2. dev、test、build 各自检查版本并生成，无需先执行 generate。生成只替换自有文件，失败保留上次可用结果。dev 仅在新版本验证成功后切换，忽略自身输出。
3. test 要运行业务测试和带装配的入口测试，build 用同一装配配置构建 bin/shop。CI 从干净检出分别执行两条命令，启动产物并访问业务接口。禁止仅凭 ./... 判定装配成功。
4. 原生 go test ./... 和 go build ./... 应在生成前通过，仅证明源码可编译及相应测试通过。原型 go build . 仅得到启动器。go run . 缺 CLI 时应给出固定版本安装命令，避免递归启动。兼容模式可能先运行启动器再运行完整应用，包级初始化、init 和 main 可能执行两次。入口只声明配置，数据库迁移、连接和后台任务放到正式应用的生命周期中。每个成功启动的应用实例执行一次启动和一次正常停止，热重启会创建新实例。跨实例迁移仍需业务保证幂等。
5. dev 直接编译并启动完整应用，build 只编译，不执行用户入口。兼容启动器只允许转交一次，若子进程仍缺装配则非零退出，透传启动错误，禁止递归。
6. 首版要求 nestix.yaml 固定的版本、实际 CLI 版本和 Go 最终选中的框架版本一致。生成前报告所有不匹配版本和修复命令，不改写项目。

## 独立 shop 验收计划（尚未执行）

通过临时 Go module proxy 提供同一测试版本，用 go install 安装带版本号的 CLI。shop 使用独立模块路径，设置 GOWORK=off，禁用本地 replace。先在无生成物时执行原生测试与编译，再为三个 CLI 命令各准备一份干净检出。故障注入应破坏本次生成的装配代码，避免旧文件被重新生成而掩盖问题。记录版本、命令、退出码、HTTP 响应及生命周期计数。

| P0 专项 | 操作与判定 |
|---|---|
| 模块 | 重复导入、菱形导入只构造一次，同名不同包各构造一次。循环、动态声明及复制均定位到源码 |
| 服务 | 验证内部与 orders 的实例一致。分别移除导入、移除导出、仅间接导入、增加第二实现、制造自环和跨模块环，均须在启动前失败 |
| 入口 | 按进程记录 init、main、启动、停止次数。dev 首次运行和生产启动各为 1/1/1/1，build 均为 0。兼容模式允许前两项重复，后两项各一次。缺 CLI、端口占用、重复转交均须有界失败，无残留进程 |
| 版本 | 同版安装通过。分别改变 CLI、配置和运行库版本，三种情况均须在生成前失败，校验文件未变化 |

### 端到端验收

| 优先级 | 操作 | 通过条件 |
|---|---|---|
| P0 | 框架仓库外关闭工作区，无本地 replace，分别从零运行 dev、test、build | 无需预生成，版本不兼容时在写文件前报错并给出修复命令 |
| P0 | 请求 /api/users/u1 和 /api/users/missing | 200 和 404 USER_NOT_FOUND，去掉 /api 后无匹配 |
| P0 | orders 调用 Lookup，再移除导出、制造歧义与循环 | 正常调用只构造一次，错误可定位且无栈溢出 |
| P0 | 改路径、写错注解、修复、删除控制器及声明 | 新旧路径正确切换，出错旧服务可用，恢复后无残留或重启循环 |
| P0 | 连续生成两次，删除生成目录后重建，故意破坏装配模板 | 正常输出一致且 Git 干净，坏装配使 test 和 build 均失败 |
| P0 | 仅复制产物到无 Go、CLI 和源码的环境 | HTTP 冒烟通过，依赖清单无框架编译器和监听器，停止时资源释放一次 |
| P1 | 在 macOS、Linux、Windows 记录冷启动、热更新、断点与兼容启动 | 报告环境、耗时、限制和复现命令，不提前承诺平台支持 |

v0.1 技术评审认可产品方向与包依赖边界。v0.2 采纳四项修订，独立 shop 的 P0 全部通过后再决定是否冻结公共 API 和启动机制。随后按 A07.6 迁移测试与原型。清理旧模板前核验备份并保护未提交修改。
