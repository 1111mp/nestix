# 请求生命周期

与 [NestJS 的执行顺序](https://docs.nestjs.com/faq/request-lifecycle)一致，Guard 放行后先进入拦截器。**调用最内层的 `next()` 才会创建输入、绑定并校验参数。** 在调用前后计时会计入参数处理耗时。要覆盖 Guard 拒绝的请求，请在中间件计时。

## 正常请求

应用启动时完成[配置读取和依赖构造](app-config.md)。下面以匹配到控制器的一次请求为例。

| 顺序 | 阶段 | 可以观察到什么 |
| --- | --- | --- |
| 1 | [中间件](middleware.md) | 全局先进入，指定路由随后进入。此时可以写请求 ID 响应头。 |
| 2 | [Guard](guards.md) | 全局、控制器、方法逐层追加。后续步骤收到检查通过后的上下文。 |
| 3 | [拦截器](interceptors.md)进入 | 全局在外，路由在内。调用 next 继续。 |
| 4 | [参数绑定](binding.md) | 按方法读取 JSON，再绑定查询和路径字段，最后统一校验。 |
| 5 | 控制器 | 调用业务服务，返回结果和错误。 |
| 6 | 拦截器退出 | 路由先处理返回值，再交给全局。 |
| 7 | HTTP 响应 | 写出成功结果或执行[错误映射](errors.md)，随后逐层返回中间件。 |

## 用三次请求定位提前返回的位置

按[示例索引](../../examples/README.md)准备示例副本。在示例 08 目录运行 `nestix dev`，另开终端执行以下命令。

~~~sh
base=http://127.0.0.1:8080/api
curl -i "$base/orders/open"
curl -i "$base/orders/open" -H 'Authorization: Bearer demo-guest'
~~~

第一条没有 Bearer 凭据，返回 401。第二条身份有效但权限不足，返回 403。两次请求都停在 Guard，框架不会继续读取正文、绑定或调用拦截器。

停止示例 08，在示例 07 目录运行 `nestix dev`，再执行以下命令。

~~~sh
curl -i http://127.0.0.1:8080/api/tasks/bad
~~~

路径参数无法转换成整数，返回 400 和 `{"code":"INVALID_ARGUMENT"}`。如果注册了拦截器，错误会先返回路由拦截器，再返回全局拦截器，最后由框架映射为 HTTP 响应。控制器没有机会查询任务，因此不会返回任务不存在的 404。

## 排查重复响应

中间件自行响应时要 Abort 并返回。拦截器短路时直接返回值或错误，由框架写响应。控制器返回错误时，外层拦截器可检查并透传错误。未恢复的 panic 由框架处理，响应尚未写出时返回 500 INTERNAL，已经写出时不会再追加一份 JSON。

两种生成布局共用以上顺序。运行中的 `nestix dev` 会在保存代码后热更新。未运行 dev 时可单独执行 `nestix generate` 检查装配，实际响应仍需启动服务验证。

---

[指南目录](README.md) · [上一篇 · HTTP 错误处理](errors.md) · [下一篇 · nestix.yaml 配置参考](configuration.md)
