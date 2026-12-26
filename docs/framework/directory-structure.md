# 目录规范

**简体中文** · [English](directory-structure.en.md)

只在根目录维护 [go.mod](../../go.mod)。开发新功能时先确认[数据归属](new-module-guide.md#先确定数据归属)，再选择目录。

## 顶层目录

| 位置 | 用途 |
| --- | --- |
| [apps](../../apps/) | `admin/api` 和 `app/api` 两个 HTTP 入口 |
| [services](../../services/) | 各领域的 RPC、用例和迁移，独立的 worker 与 scheduler，以及任务注册入口 |
| [pkg](../../pkg/) | 跨进程技术包，业务实体保留在领域内 |
| [cmd](../../cmd/) | `keygen` 用于本地密钥生成与校验，`probe` 用于容器探活 |
| [web/admin](../../web/admin/) | Vue 3 管理端、资源校验和类型生成脚本 |
| [deploy](../../deploy/) | Compose、Dockerfile、Nginx、可选观测组件配置 |
| [scripts](../../scripts/) · [Makefile](../../Makefile) | 初始化、开发进程、生成、检查与集成验证 |
| [tools](../../tools/versions.env) · [templates/goctl](../../templates/goctl/README.md) | 锁定工具版本与生成模板 |
| [tests](../../tests/) · [CI](../../.github/workflows/ci.yaml) | 测试身份样例、运行镜像检查与流水线。业务测试与 Go 包同目录 |
| [docs/](../README.md) | 项目文档入口，业务说明使用独立子目录 |
| [docs/framework/](README.md) | 框架架构、开发和运维说明 |
| [docs/openapi/](../openapi/) | `make gen-web` 生成的 Swagger 2 与 OpenAPI 3 文件 |
| `.ai-context/go-zero/` · `.agents/skills/zero-skills/` | 可选的 go-zero 工作流和技能，接入方式见 [AI 辅助开发](ai-development.md) |

`make init` 使用 [.env.example](../../.env.example) 准备 `.env` 和 `logs/`。`.tools/bin/`、`bin/`、`web/admin/dist/`、`.tmp/` 及 `.data/files` 分别用于工具、Go 产物、前端产物、临时文件及本机私有存储。这些本地产物和凭据不进入 Git。

## HTTP API 目录

两个入口的组织方式相同。以 [admin-api](../../apps/admin/api/README.md) 为例。

```text
apps/admin/api/
├── admin.go                       进程入口
├── desc/
│   ├── admin.api                  导入各子契约
│   ├── base.api                   公共类型
│   ├── auth/auth.api              管理员认证
│   ├── member/users.api           后台会员管理
│   └── system/                    management、menu、audit、settings、files、ping、schedules
├── etc/admin-api.yaml             进程配置
└── internal/
    ├── config/                    配置类型
    ├── handler/                   routes.go、按 group 生成的 handler
    ├── logic/                     RPC 编排和 DTO 转换
    ├── middleware/                浏览器来源、身份等中间件
    ├── svc/service_context.go     依赖装配
    └── types/types.go             契约派生类型
```

[C 端入口](../../apps/app/api/README.md)使用 `app.go`、[desc/app.api](../../apps/app/api/desc/app.api) 和 `etc/app-api.yaml`。两个 API 不导入对方的 internal。HTTP 契约的分组决定 handler 与 logic 的相对路径，例如 [settings](../../apps/admin/api/desc/system/settings.api) 对应 [list_settings_handler.go](../../apps/admin/api/internal/handler/settings/list_settings_handler.go)。

## 任务进程

```text
services/
├── scheduler/                   调度进程
│   ├── main.go
│   ├── etc/scheduler.yaml
│   └── internal/                config、svc
├── worker/                      消费与 outbox 投递进程
│   ├── main.go
│   ├── etc/worker.yaml
│   └── internal/                config、svc
└── internal/jobs/registry.go    组装各领域提供的处理器和调度来源
```

[注册入口](../../services/internal/jobs/registry.go)分别构建 worker 和 scheduler 所需的依赖。两个进程各有独立的配置、健康检查、日志和停机流程。[新增任务](files-and-tasks.md#扩展与验证)时在所属领域实现业务逻辑。

## 业务领域目录

```text
services/system/
├── rpc/
│   ├── system.go                  入口
│   ├── system.proto               公开服务与消息
│   ├── pb/                        protobuf 及 gRPC 代码
│   ├── system/                    goctl 生成客户端
│   ├── etc/system.yaml            进程配置
│   └── internal/                  config、server、logic、svc
├── internal/
│   ├── application/               auth、health、management、jobs
│   ├── audit/                     白名单审计快照
│   ├── authorization/             Casbin 与权限版本
│   ├── filemeta/                  文件元数据规则
│   ├── model/                     领域表映射
│   ├── repository/                查询、锁与事务
│   └── task/                      任务类型和消息协议
├── jobs/                          对外提供 Worker 和 Scheduler 注册函数
├── cmd/system/                    migrate、bootstrap、disable
├── migrations/                    goose SQL、Go 迁移和嵌入代码
└── resources/                     领域权限常量、Casbin 模型、生成的页面组件和图标清单
```

`rpc/internal` 仅供 RPC 进程使用。领域内部的用例、授权、仓储和消息定义保留在 `services/system/internal`。[system/jobs](../../services/system/jobs/) 负责连接本领域用例与任务进程。

[member](../../services/member/README.md) 包含 `rpc/member.proto`、`rpc/member/` 客户端、`internal/application/account` 和 `management`、仓储与模型、`cmd/member/` 迁移入口及本领域资源。没有异步任务的领域无需创建 `jobs/`。

## 依赖约束

| 来源 | 允许依赖 | 禁止依赖 |
| --- | --- | --- |
| `apps/*/api` | RPC 的 pb/client、`pkg`、自身 internal | 领域 model/repository/application、其他 API 的 internal |
| 领域 RPC | 自己的 internal、其他领域公开 RPC client、`pkg` | 其他领域内部实现与数据库 |
| `services/worker`、`services/scheduler` | 自身 internal、`services/internal/jobs`、`pkg` | 领域实现、其他进程的 internal |
| `services/internal/jobs` | `services/<领域>/jobs`、`pkg` | 领域私有模型、仓储、RPC handler |
| `services/<领域>/jobs` | 本领域用例和消息定义、`pkg` | 跨域模型和仓储、进程注册清单 |
| 领域 application | 本领域数据访问、抽象依赖、`pkg` | HTTP request/response、API DTO、RPC handler |
| `pkg` | 标准库与通用第三方库 | `apps`、`services`、具体用户或订单模型 |
| `web/admin` | HTTP 契约、自己的共享组件 | 后端数据库模型、内部 RPC 类型 |

跨领域任务不能通过导入其他领域私有 payload、直接写其队列绕过领域入口。先调用目标领域 RPC，由目标领域生成任务。公开事件另设版本化契约，按真实需求引入。

公共包按职责划分。

| 包 | 职责 |
| --- | --- |
| `pkg/xerr` | 通用错误类型、稳定错误码与 RPC 映射 |
| `pkg/xhttp` | HTTP 响应、访问日志、流式传输和生产配置校验 |
| `pkg/identity` | JWT 签发、验签和刷新凭据派生 |
| `pkg/rpcx` | 服务身份、metadata 与错误适配的共用逻辑 |
| `pkg/dbx` | 数据库连接与错误处理 |
| `pkg/taskx` | 注册校验、精确路由、Redis 时段锁、RabbitMQ 发布确认与重连、健康检查与停机 |
| `pkg/authlimit`、`pkg/clientip` | 认证限流、可信代理和地址解析 |
| `pkg/timezone` | 统一时区校验与加载 |
| `pkg/storage` | 本地及 S3 兼容存储的技术接口 |

go-zero 已提供的日志、配置、熔断等直接使用，不为了统一名字再套一层空包装。`make check` 检查单模块和部分 import 边界，其余由 Go 的 `internal` 规则和代码审查约束。

## 管理后台目录

[管理端](../../web/admin/README.md)的 `src/features/` 按业务组织，`src/components/` 与 `src/composables/` 存放共享组件和逻辑。路由与权限见[菜单管理](authorization.md#菜单管理)。

## 命名与配置

- Go 包名采用小写简短单词。手写文件使用 `snake_case.go`，类型与方法使用 Go 常规命名。
- 进程、容器名使用 `admin-api`、`system-rpc` 等短横线形式。目录按 `apps/admin/api`、`services/system/rpc` 表达层级。
- HTTP 资源使用复数名词，前缀为 `/admin-api/v1` 与 `/api/v1`。JSON 使用 camelCase。
- Protobuf package 使用 `goseed.<domain>.v1`，字段使用 snake_case，明确完整 `go_package`。
- SQL 表使用复数 snake_case，迁移由领域拥有。Redis key 同时包含项目、环境、领域。
- 可提交 YAML 使用环境变量占位。`*.local.yaml`、真实 `.env`、证书、构建产物、日志不提交。

每个进程从自身配置构造依赖，不从工作目录隐式寻找一个根级“万能配置”。所有脚本以仓库根目录为入口并使用明确路径，部署命令显式传入配置文件。

## 生成文件的所有权

| 文件类型 | 所有权 | 变更方式 |
| --- | --- | --- |
| `.api`、`.proto` | 人工维护的契约 | 先改契约，再生成 |
| `types.go`、`routes.go`、`*.pb.go`、RPC client/server 转接文件 | 生成器 | 修改契约或模板，重新生成 |
| 初始 handler、logic、config、ServiceContext、main | 生成骨架后由项目维护 | 保持生成器约定。新增方法交由 goctl 补充 |
| application、repository、迁移、前端 feature | 业务开发者 | 正常修改和验证 |
| `docs/openapi/*.json`、`web/admin/src/api/generated/*.ts` | 派生文档和类型 | `make gen-web` 从 HTTP 契约生成 |
| `services/system/resources/components.generated.json` | 可绑定的页面组件名称 | 在 `web/admin/src/features/` 增删 `*Page.vue` 后运行 `make gen-web` |
| `services/system/resources/icons.generated.json` | 可用的菜单图标名称 | 更新 `@element-plus/icons-vue` 后运行 `make gen-web` |

具体保留或覆盖行为取决于固定的 goctl 版本和模板。生成脚本必须验证重复生成不会覆盖手写内容。升级工具或模板时先在临时目录比较结果。删除或重命名接口后，审查并清理遗留骨架文件，不能只运行生成命令就认为清理完成。
