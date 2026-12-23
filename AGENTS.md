# 开发规则

先读 [README](README.md)，按任务查看[架构](docs/framework/architecture.md)、[目录规范](docs/framework/directory-structure.md)和[开发约定](docs/framework/development-guide.md)。本版使用 `.env`、Compose 项目 `goseed` 和网关 `8088`。任务使用 RabbitMQ、robfig/cron 和 Redis 锁，允许多个调度副本。

## 工程边界

- 根目录只保留一个 [go.mod](go.mod)。用 `go list -m` 读取模块路径，不根据产品名、仓库名或本地目录推断。
- `apps/admin/api` 服务后台，`apps/app/api` 服务 C 端。API 只通过 RPC 访问业务，不直接读表或导入领域内部实现。
- `services/<domain>/internal` 仅由本领域的 RPC、worker、scheduler 和命令使用。共享用例放在 application，禁止跨进程导入 logic，事务不跨 RPC。
- 默认使用 GORM。公共包不放业务实体，不重复封装 go-zero 的能力。由各进程的 ServiceContext 显式装配依赖，禁止可变的全局数据库、缓存或策略对象。
- system 管理管理员身份、菜单、角色与权限。member 独立维护数据库、账号、JWT 标识与密钥、Cookie 和会话。跨域管理授权走 `CheckAccess`。
- 分别校验用户身份、服务身份和资源权限。禁止信任客户端提供的身份、角色和外部追踪头。日志不记录凭据、正文或原始查询串。
- 任务按至少一次投递设计，业务操作必须幂等。菜单显隐与角色授权分开。管理端使用 Vue 3、TypeScript 和 Element Plus，按 feature 组织。

## 开发与生成

- 新模块参考[会员样板教程](docs/framework/new-module-guide.md)。先改 `.api` 或 `.proto`，再通过 `make gen` 或对应子命令生成。仅修改业务逻辑时无需重新生成。
- 版本以 [工具清单](tools/versions.env) 和 `go.mod` 为准。先检查工具版本与 `--help`，使用 `--style go_zero`。工具装到 `.tools`，不擅自升级全局环境。
- 遵守[文件所有权](docs/framework/directory-structure.md#生成文件的所有权)。保留手写实现，禁止直接修改派生文件、生成客户端、路由和页面组件清单。校验 HTTP 响应、错误码及文档一致，避免重复包裹。
- 框架说明放 `docs/framework/`，接口产物由 `make gen-web` 写入 `docs/openapi/`，业务说明按主题放在 `docs/` 下。

## 官方参考

需要 go-zero 实现资料时按 [AI 开发](docs/framework/ai-development.md) 读取 `.ai-context/go-zero/00-instructions.md` 和相关工作流，按需查阅 `.agents/skills/zero-skills/SKILL.md`。缺少子模块时先执行 `git submodule update --init --recursive`，无法恢复时查阅对应上游文档并说明限制。按项目边界和固定版本调整示例，遵守用户明确要求。不自动运行参考库安装脚本、修改全局配置或启用 MCP。

## 验证与交付

- 纯文档变更检查相对链接、示例、目录和术语。业务开发按[验证清单](docs/framework/development-guide.md#验证要求)执行 `make check test build`，Go 改动另做格式化与必要的依赖整理，涉及并发时补 race 测试。
- 工具、契约和模板变化需运行 `make verify-gen`，确认重复生成结果一致且保留手写实现。部署或升级前查看[部署指南](docs/framework/deployment.md)。
- 只报告实际执行的检查和已实现的能力。按用户指定范围工作，架构讨论不自动扩展为业务实现或远端发布。
