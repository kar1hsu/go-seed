# AI 开发

[AGENTS.md](../../AGENTS.md) 定义工程边界、生成规则和交付要求。两个上游参考库通过 [.gitmodules](../../.gitmodules) 固定在仓库记录的提交，服务运行无需加载它们。

```bash
git submodule update --init --recursive
git submodule status
```

| 用途 | 仓库内入口 | 上游 |
| --- | --- | --- |
| 选择契约与生成流程 | [入口](../../.ai-context/go-zero/00-instructions.md) · [工作流](../../.ai-context/go-zero/workflows.md) | [ai-context](https://github.com/zeromicro/ai-context) |
| 查阅 REST、RPC、数据库或 goctl 示例 | [技能入口](../../.agents/skills/zero-skills/SKILL.md) · [参考资料](../../.agents/skills/zero-skills/references/) | [zero-skills](https://github.com/zeromicro/zero-skills) |

`make doctor` 检查入口文件和工具版本。有终端的助手可直接使用[生成命令](development-guide.md#开发命令)。项目沿用 GORM、固定版本和[本地模板](../../templates/goctl/README.md)，不要用上游示例覆盖现有代码。只有无法运行终端的 MCP 客户端才需要另行评估 [mcp-zero](https://github.com/zeromicro/mcp-zero)。
