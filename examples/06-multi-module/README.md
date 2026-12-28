# 06 · 跨模块依赖

沿用 05 的包内发现，把称呼逻辑拆到 names 模块。根模块接入 greetings，由 greetings 声明它直接使用的 names。发现不会自动导出服务。

[names](internal/names/module.go) 导出 Formatter 接口。[greetings](internal/greetings/module.go) 直接导入 names.Module，[控制器](internal/greetings/controller.go) 只依赖接口。

## 运行

先按[示例索引](../README.md)准备本地预览 CLI。在已激活的终端从 `~/nestix-examples` 运行以下命令。按 Ctrl+C 停止。

~~~sh
cd examples/06-multi-module
nestix dev
~~~

另开终端请求，预期 HTTP 200。

~~~sh
curl -i http://127.0.0.1:8080/api/hello/Ada
# "Hello, Dr. Ada!"
~~~

## 动手验证

在示例副本中，把控制器的 `Names names.Formatter` 改为 `Names *names.Service`。任选一种方式验证，完成后恢复原代码并保存。

- **热更新**　保持 `nestix dev` 运行，保存修改。终端会提示具体类型不可见，因为 names 只导出了 Formatter 接口。若旧服务仍在运行，请求仍会返回旧结果。
- **只检查装配**　未运行 dev 时，在副本根目录执行 `nestix generate`，复查模块可见性诊断。修复后可运行 `nestix test` 验证。

[阅读指南 · 跨模块注入](../../docs/guides/components.md)
