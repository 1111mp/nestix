# 排查依赖注入错误

先看错误发生的阶段。生成期的 `[generation]` 表示模块图无法装配，先检查报错位置的类型和模块声明。启动期的 `nestix [startup]` 表示 Provider 构造函数返回了错误，先读末尾的具体原因。两种失败都会阻止这次启动进入 HTTP 监听。

## 复现并修复

使用包含本功能的同版本 CLI 和框架。在新建的练习项目中，将 `app.module.go` 替换为以下内容。保留脚手架的入口。

```go
package main

import (
    "errors"

    "github.com/1111mp/nestix"
)

type Store struct{}
type Catalog struct{}

func NewStore() (*Store, error) {
    return nil, errors.New("store is offline")
}

func NewCatalog(store *Store) *Catalog {
    return &Catalog{}
}

var AppModule = nestix.Module{
    Providers: []any{NewCatalog},
}
```

在项目根目录直接运行：

```sh
nestix dev
```

1. 找到 `AppModule.NewCatalog`、`argument[0]` 和 `missing provider [generation]`。第一个参数需要 `*Store`，模块只注册了使用方。参数从 0 开始编号，字段注入则显示字段名。
2. 把列表改为 `[]any{NewStore, NewCatalog}`，保存后查看新诊断。此时依赖已能解析，`nestix [startup]` 会指出 `AppModule.NewStore`、使用方 `AppModule.NewCatalog` 和原因 `store is offline`。
3. 删除 `errors` 导入，把 NewStore 的返回语句改为 `return &Store{}, nil`。保存后应能正常启动。若开发进程已退出，重新运行 `nestix dev`。

## 按诊断检查模块

| 提示 | 检查和修复 |
|---|---|
| `missing provider` | 核对参数或字段的指针类型，在本模块的 Providers 注册实现。模块图只包含从根模块可达的声明，完全未引用的模块不会出现在候选中。 |
| `not exported` | 提供方已在可见范围内，检查其 Exports。跨模块按导出的精确类型匹配，例如需要 Lookup 时导出 `nestix.Export[Lookup]()`。 |
| `not imported` | 提供方已导出该类型。普通模块需要使用方直接导入，间接导入不会传递可见性。全局模块仍需显式导出。 |
| `outside scope` | 检查上游模块或动态模块。若提供方已依赖使用方，反向导入会形成环，可将共享实现抽到双方都能导入的独立模块。 |
| `multiple candidate modules` | 当前没有可见实现，但有多个潜在来源。列表按模块标识排序，顺序不代表优先级。先确认业务归属，再检查导入方向和导出类型。 |
| `duplicate registration`、`duplicate global export` | 对照两个声明位置，移除重复注册或重复全局导出。启用自动发现时也要检查手动注册。 |
| `ambiguous providers` | 已有多个可见实现。保留一个匹配项，或缩小接口范围使实现唯一。 |
| `dependency cycle` | 沿参数或字段链找到重复出现的 Provider，移除一条依赖或抽取共享逻辑。模块变量相互引用时也可能先出现 Go 的 initialization cycle。 |

## 启动错误与敏感信息

即使没有使用方，框架也会构造已注册的 Provider。有多个使用方时，启动诊断只展示其中一个直接使用方。可对 `App.Listen` 的返回值使用 `errors.Is` 或 `errors.As` 追溯原始错误。

[应用配置](app-config.md)错误优先显示脱敏后的诊断。自定义构造函数返回的普通错误会显示原文，避免写入密码、令牌或连接串。更多示例见 [Provider 初始化错误](provider-errors.md)和[依赖注入](dependency-injection.md)。

## 消费方和提供方各自声明了同名接口

以 [T56 订单项目](../../tests/t56) 为例，`orders` 已导入 `products`。如果 `orders.SQLite.Inventory` 使用本包新声明的 `orders.Stock`，即使方法完全相同，`products` 导出的 `*products.Inventory` 或 `products.Stock` 都不能满足这个跨模块依赖。让 `products` 反过来导入 `orders` 会形成 Go 包循环引用。

在 `products.Module.Exports` 中注册 `nestix.Export[Stock]()`，将订单字段类型改为 `products.Stock`，再运行 `nestix generate`。需要保留本地名称时，可用类型别名 `type Stock = products.Stock`。双方也可以引用独立共享包中的同一接口。
