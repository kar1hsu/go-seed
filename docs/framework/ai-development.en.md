# AI-assisted development

[简体中文](ai-development.md) · **English**

The [framework guide](README.en.md) collects the project conventions. You can start services, generate code, and run tests without creating `AGENTS.md` or downloading AI reference materials.

## Project rules

Each team maintains its own `AGENTS.md` in the repository root. If you use Codex, adapt the following example and add your team's domain boundaries, collaboration practices, and release procedures. `make new` preserves existing rules.

```markdown
# Project development guidelines

- Read `README.en.md` first. In `docs/framework/`, consult `architecture.en.md`, `directory-structure.en.md`, and `development-guide.en.md` as needed for the task.
- Confirm the module path with `go list -m`. When changing an interface, edit the `.api` or `.proto` file first, then run the project's generators to update derived files.
- Follow `docs/framework/new-module-guide.en.md` when adding business features and `docs/framework/admin-ui.en.md` when changing the admin panel.
- For go-zero examples, see `docs/framework/ai-development.en.md` and choose examples that fit the project's conventions.
- Keep changes and verification within the scope of the task. Report the checks you ran and anything left unverified. For an evaluation only, do not change code or deploy.
```

## Load references as needed

Two Git submodules provide workflows and implementation examples. [.gitmodules](../../.gitmodules) records their sources, and the main repository pins a commit for each. Initialize only the directories you need.

| Resource | Local entry point | How to use it |
| --- | --- | --- |
| [ai-context](https://github.com/zeromicro/ai-context) | `.ai-context/go-zero/00-instructions.md` | Read the instructions first, then choose a task workflow from `workflows.md` in the same directory. |
| [zero-skills](https://github.com/zeromicro/zero-skills) | `.agents/skills/zero-skills/SKILL.md` | Consult the REST, RPC, or goctl examples under the adjacent `references/` directory as needed. |

```bash
git submodule update --init --recursive -- .ai-context/go-zero .agents/skills/zero-skills
git submodule status -- .ai-context/go-zero .agents/skills/zero-skills
```

`make doctor` checks local development tools and Docker. If an AI entry file is missing, it simply reports the path. If the submodules cannot be downloaded, consult the upstream repositories in the table and identify the references you used. You can skip the upstream installation scripts and leave global settings unchanged.

## Use the references in this project

Assistants with terminal access should run the [project's code generation commands](development-guide.en.md#development-commands) directly. When adapting upstream examples, keep the project's single Go module, GORM, [pinned tool versions](../../tools/versions.env), and [local templates](../../templates/goctl/README.md). Only clients without terminal access need to evaluate [mcp-zero](https://github.com/zeromicro/mcp-zero) separately. MCP is disabled by default in this project.
