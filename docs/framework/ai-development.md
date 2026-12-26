# AI 辅助开发

**简体中文** · [English](ai-development.en.md)

框架约定集中在[框架指南](README.md)。启动服务、生成代码和运行测试都无需创建 `AGENTS.md` 或下载 AI 资料。

## 项目规则

项目根目录的 `AGENTS.md` 由团队自行维护。使用 Codex 时可按需采用以下示例，再补充业务边界、协作和发布约定。`make new` 保留已有规则。

```markdown
# 项目开发约定

- 先读 `README.md`，按任务查阅 `docs/framework/` 下的 `architecture.md`、`directory-structure.md` 和 `development-guide.md`。
- 用 `go list -m` 确认模块路径。改接口先改 `.api` 或 `.proto`，再用项目的生成命令更新派生文件。
- 新增业务参考 `docs/framework/new-module-guide.md`，修改管理端参考 `docs/framework/admin-ui.md`。
- 需要 go-zero 示例时参考 `docs/framework/ai-development.md`，按项目约定选用。
- 按任务范围修改和验证，说明实际执行的检查和未验证项。仅做方案评估时不修改代码或发布。
```

## 按需加载参考资料

两个 Git 子模块分别提供工作流和实现示例。[.gitmodules](../../.gitmodules) 记录来源，主仓库锁定各自的提交。可只初始化需要的目录。

| 资料 | 本地入口 | 用途 |
| --- | --- | --- |
| [ai-context](https://github.com/zeromicro/ai-context) | `.ai-context/go-zero/00-instructions.md` | 先读入口，再从同目录的 `workflows.md` 选择任务流程 |
| [zero-skills](https://github.com/zeromicro/zero-skills) | `.agents/skills/zero-skills/SKILL.md` | 按任务查阅同目录 `references/` 中的 REST、RPC 或 goctl 示例 |

```bash
git submodule update --init --recursive -- .ai-context/go-zero .agents/skills/zero-skills
git submodule status -- .ai-context/go-zero .agents/skills/zero-skills
```

`make doctor` 检查本机开发工具和 Docker，缺少 AI 入口文件时只提示路径。无法下载子模块时可查阅表中的上游仓库，并说明使用了哪些资料。无需运行上游安装脚本或修改全局配置。

## 在项目中使用

有终端的助手直接运行[项目生成命令](development-guide.md#开发命令)。采用上游示例时保留当前项目的单一 Go module、GORM、[固定工具版本](../../tools/versions.env)和[本地模板](../../templates/goctl/README.md)。只有无法运行终端的客户端才需要另行评估 [mcp-zero](https://github.com/zeromicro/mcp-zero)，项目默认不启用 MCP。
