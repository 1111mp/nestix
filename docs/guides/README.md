# Nestix 开发指南

Nestix 用控制器接收 HTTP 请求，用服务处理业务，再用模块把两者组织起来。第一次使用，从[第一步](first-steps.md)开始。想给已有项目加功能，直接打开对应章节。每篇教程都可以单独阅读。

## 从哪里开始

- **第一次写接口**。跟着[第一步](first-steps.md)创建项目，看到 `"Hello, World!"` 后，去[控制器](controllers.md)把固定问候改成从 URL 读取姓名。
- **已经有一个接口**。读[中间件](middleware.md#接入已有项目)给它加响应头，读[守卫](guards.md#接入已有项目)限制访问，或读[拦截器](interceptors.md#接入已有项目)改变成功响应的格式。每章都有完整文件和具体注册位置。
- **请求失败了**。401 先查[守卫](guards.md)，400 先核对[输入字段](binding.md)，业务异常看[错误处理](errors.md)。不确定哪个函数执行过，可以按[请求生命周期](request-lifecycle.md)加日志。

跟着章节做只需要 Go 和 curl，无需下载框架仓库。每章都会创建独立项目，可以单独练习。已有项目请保留自己的入口和模块，只合并本章用到的声明与注册代码。教程固定使用同一份 CLI 和框架版本，避免安装后遇到 API 不一致。

如果已经下载源码，可以直接[运行仓库示例](../../examples/README.md)，快速对照结果。

维护框架或准备修改请求链时，先看[框架设计](../design/README.md)，了解行为约束、设计取舍和验证方法。

## 概览 · Overview

| 章节 | 学完你能做什么 | 示例 |
| --- | --- | --- |
| [第一步](first-steps.md) | 创建应用，启动第一个 HTTP 接口 | [01-hello-world](../../examples/01-hello-world/README.md) |
| [控制器](controllers.md) | 把 GET 请求交给一个方法，读取路径参数 | [02-controller](../../examples/02-controller/README.md) |
| [服务与 Provider](providers.md) | 把问候逻辑移出控制器，注入可复用的服务 | [03-provider](../../examples/03-provider/README.md) |
| [模块](modules.md) | 将控制器和服务组织成可导入的业务模块 | [05-module](../../examples/05-module/README.md) |
| [动态模块](dynamic-modules.md) | 用固定参数或配置工厂注册共享客户端 | [17-dynamic-modules](../../examples/17-dynamic-modules/README.md) |
| [异常过滤器](filters.md) | 按方法、控制器和全局策略处理错误 | [18-filters](../../examples/18-filters/README.md) |
| [读取当前请求](execution-context.md) | 读取请求头中的追踪编号 | [19-execution-context](../../examples/19-execution-context/README.md) |
| [用方法策略覆盖控制器策略](metadata.md) | 在模块注册 Policy，注入 Reflector | [20-metadata](../../examples/20-metadata/README.md) |
| [声明布尔注解](decorators.md) | 先用 @Decorator 声明键，再用 @Featured 标记方法 | [21-decorators](../../examples/21-decorators/README.md) |
| [清理输入再校验](pipes.md) | 绑定 JSON 后，Trim 去掉首尾空格 | [22-pipes](../../examples/22-pipes/README.md) |
| [创建资源并返回 201](http-response.md) | 用 curl 查看状态行和 X-Result 响应头 | [23-http-response](../../examples/23-http-response/README.md) |
| [验证请求复用和瞬态隔离](injection-scopes.md) | 两个服务都注入同一个请求对象，各自获得独立的瞬态对象 | [24-injection-scopes](../../examples/24-injection-scopes/README.md) |
| [中间件](middleware.md) | 设置响应头，限制指定接口的访问 | [09-middleware](../../examples/09-middleware/README.md) |
| [异常处理](errors.md) | 将业务错误映射为 HTTP 状态码 | [13-errors](../../examples/13-errors/README.md) |
| [参数绑定与校验](binding.md) | 读取 JSON，拒绝无效输入 | [11-binding](../../examples/11-binding/README.md) |
| [守卫](guards.md) | 为单个接口检查身份 | [10-guards](../../examples/10-guards/README.md) |
| [拦截器](interceptors.md) | 给成功响应加上 data 字段 | [12-interceptors](../../examples/12-interceptors/README.md) |

## 基础知识 · Fundamentals

| 章节 | 学完你能做什么 | 示例 |
| --- | --- | --- |
| [依赖注入](dependency-injection.md) | 给服务注入另一个服务 | [04-dependency-injection](../../examples/04-dependency-injection/README.md) |
| [依赖注入错误诊断](di-diagnostics.md) | 定位缺失、不可见、重复和循环依赖 | [复现并修复](di-diagnostics.md#复现并修复) |
| [跨模块注入](components.md) | 在问候模块中使用另一个模块提供的称谓服务 | [06-multi-module](../../examples/06-multi-module/README.md) |
| [Provider 初始化错误](provider-errors.md) | 在依赖不可用时停止启动 | [15-provider-errors](../../examples/15-provider-errors/README.md) |
| [请求生命周期](request-lifecycle.md) | 从日志判断请求在哪里停止 | [16-request-lifecycle](../../examples/16-request-lifecycle/README.md) |

## 应用 · Application

| 章节 | 学完你能做什么 | 示例 |
| --- | --- | --- |
| [应用配置](app-config.md) | 从 .env 加载并跨模块注入 | [14-app-config](../../examples/14-app-config/README.md) |
| [初始化、测试与关闭](application-lifecycle.md) | 不监听端口测试完整请求链，管理应用资源 | 完整 HTTP 测试示例 |
| [HTTP Server 配置](http-server.md) | 在入口调整连接超时与请求头限制 | 可选入口配置 |
| [业务请求超时](request-timeout.md) | 设置全局或路由预算，到期返回 408 并通知业务取消 | 可选入口配置与取消示例 |
| [优雅停机](graceful-shutdown.md) | 处理关闭信号，用 ListenContext 接入项目统一的服务管理 | 入口与关闭顺序示例 |

## 命令行 · CLI

| 章节 | 学完你能做什么 | 示例 |
| --- | --- | --- |
| [CLI 配置](configuration.md) | 选择生成布局并检查 CLI 版本 | 配置参考 |

## 综合练习 · Tutorials

- [任务 API](../../examples/07-rest-api/README.md) 练习增删改查。
- [商城](../../examples/08-shop/README.md) 练习跨模块调用与订单权限。
- [从零创建用户查询 API](getting-started.md) 练习脚手架、测试与构建。
