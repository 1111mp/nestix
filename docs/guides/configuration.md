# nestix.yaml 配置参考

业务环境变量、默认值和启动校验见[应用配置](app-config.md)。

在项目根目录编辑 `nestix.yaml`，将它和 `go.mod` 一起提交。开发时直接运行 `nestix dev`。

| 字段 | 必填 | 作用 |
| --- | --- | --- |
| `cliVersion` | 是 | 锁定 CLI 精确版本，须与实际 CLI 和 Go 选中的 Nestix 依赖版本一致 |
| `generate.layout` | 否 | 从 v0.1.2 起支持 `single`（默认）和 `modular` |

## 选择生成布局

如果应用主要写在一个 Go 包里，保留默认值即可。下面使用与本套教程相同的 CLI 版本。已有项目保留自己的 cliVersion，只添加或修改 generate 部分。

~~~yaml
cliVersion: v0.1.3-0.20261228025118-209d111e3e0c
generate:
  layout: modular
~~~

- `single` 将装配代码集中写入 `.nestix/generated/assembly.go`。省略整个 `generate` 段效果相同。
- `modular` 适合经常独立修改不同业务包的项目。入口包内的声明仍在入口装配，把多个模块都放在入口包里不会拆开它们。

例如，订单和用户分别位于独立包时，只改订单逻辑，Go 有机会复用用户包相关的编译缓存。小项目可能更慢。可在两种布局下分别预热，再反复修改同一方法，比较保存到服务重新就绪的时间。参见[合成项目基准](../v0.1.2.md)。

## 生效与回退

保存配置会触发正在运行的 `nestix dev` 重建。`nestix generate`、`nestix test`、`nestix build` 和兼容入口 `go run .` 也使用该配置。分包后可查看 `.nestix/generated/overlay.json` 中虚拟包路径与实际源码的映射。无需手动导入、修改或提交生成物。

要回退，将值改成 `single` 或移除整个 `generate` 段。下次成功构建会清理过期分包文件。

## 常见错误

- 版本不匹配时，核对项目锁定值、当前 CLI 和 Go 实际选中的依赖版本，按报错提示同步升级。
- 出现未知字段时，检查 CLI 版本、字段拼写和 YAML 缩进。布局值区分大小写，不能填写 `auto`。
- 遇到生成锁冲突时，等同一项目的另一个命令完成写入后重试。

---

[指南目录](README.md) · 上一篇 [应用配置](app-config.md)
