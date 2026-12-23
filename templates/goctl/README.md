# goctl 生成模板

这里保存 goctl 1.10.2 的 API 与 RPC 模板，初始来源为 `goctl template init`。沿用 go-zero 的 [MIT 许可证](LICENSE)。项目的 [API handler 模板](api/handler.tpl) 将参数解析错误交给 `pkg/xerr` 处理。

[生成脚本](../../scripts/gen.sh) 显式传入 `--home templates/goctl` 和 `--style go_zero`。生成文件与手写实现的界限见[目录规范](../../docs/framework/directory-structure.md#生成文件的所有权)。

升级时在独立目录导出新模板，对照 [工具版本](../../tools/versions.env) 和现有定制逐项合并。不要在当前目录直接初始化覆盖。更新后在仓库根目录执行 `make gen`、审查差异并执行 `make verify-gen`。
