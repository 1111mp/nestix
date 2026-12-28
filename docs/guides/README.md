# Nestix 开发指南

Nestix 用控制器接收 HTTP 请求，用服务处理业务，再用模块把两者组织起来。第一次使用，从[第一步](first-steps.md)开始。想给已有项目加功能，直接打开对应章节。每篇教程都可以单独阅读。

示例列链接到可运行的项目。下载仓库后，在根目录执行 `python3 examples/run.py 09-middleware` 即可体验中间件。换成对应的目录名即可运行其他项目。[运行环境与说明](../../examples/README.md)

## 概览 · Overview

| 章节 | 学完你能做什么 | 示例 |
| --- | --- | --- |
| [第一步](first-steps.md) | 创建应用，启动第一个 HTTP 接口 | [01-hello-world](../../examples/01-hello-world/README.md) |
| [控制器](controllers.md) | 把 GET 请求交给一个方法，读取路径参数 | [02-controller](../../examples/02-controller/README.md) |
| [服务与 Provider](providers.md) | 把问候逻辑移出控制器，注入可复用的服务 | [03-provider](../../examples/03-provider/README.md) |
| [模块](modules.md) | 将控制器和服务组织成可导入的业务模块 | [05-module](../../examples/05-module/README.md) |
| [中间件](middleware.md) | 设置响应头，限制指定接口的访问 | [09-middleware](../../examples/09-middleware/README.md) |
| [异常处理](errors.md) | 将业务错误映射为 HTTP 状态码 | [13-errors](../../examples/13-errors/README.md) |
| [参数绑定与校验](binding.md) | 读取 JSON，拒绝无效输入 | [11-binding](../../examples/11-binding/README.md) |
| [守卫](guards.md) | 为单个接口检查身份 | [10-guards](../../examples/10-guards/README.md) |
| [拦截器](interceptors.md) | 给成功响应加上 data 字段 | [12-interceptors](../../examples/12-interceptors/README.md) |

## 基础知识 · Fundamentals

| 章节 | 学完你能做什么 | 示例 |
| --- | --- | --- |
| [依赖注入](dependency-injection.md) | 用构造函数初始化服务 | [04-dependency-injection](../../examples/04-dependency-injection/README.md) |
| [跨模块注入](components.md) | 在问候模块中使用另一个模块提供的称谓服务 | [06-multi-module](../../examples/06-multi-module/README.md) |
| [Provider 初始化错误](provider-errors.md) | 在依赖不可用时停止启动 | [15-provider-errors](../../examples/15-provider-errors/README.md) |
| [请求生命周期](request-lifecycle.md) | 从日志判断请求在哪里停止 | [16-request-lifecycle](../../examples/16-request-lifecycle/README.md) |

## 应用 · Application

| 章节 | 学完你能做什么 | 示例 |
| --- | --- | --- |
| [应用配置](app-config.md) | 读取并校验环境变量 | [14-app-config](../../examples/14-app-config/README.md) |

## 命令行 · CLI

| 章节 | 学完你能做什么 | 示例 |
| --- | --- | --- |
| [CLI 配置](configuration.md) | 选择生成布局并检查 CLI 版本 | 配置参考 |

## 综合练习 · Tutorials

- [任务 API](../../examples/07-rest-api/README.md) 练习增删改查。
- [商城](../../examples/08-shop/README.md) 练习跨模块调用与订单权限。
- [从零创建用户查询 API](getting-started.md) 练习脚手架、测试与构建。
