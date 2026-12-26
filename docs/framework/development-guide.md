# 开发与测试

**简体中文** · [English](development-guide.en.md)

按[本地开发](../../README.md#本地开发)准备依赖，从仓库根目录执行命令。项目以 [go.mod](../../go.mod) 和[工具清单](../../tools/versions.env)锁定版本。`make tools` 将生成器安装到项目的 `.tools/`，直接调用工具前先核对版本和 `--help`。

开发新功能时，先按[服务边界](architecture.md#服务边界)确定数据归属，再按[依赖约束](directory-structure.md#依赖约束)选择目录。可参照[会员样板](new-module-guide.md)完成一次从契约到页面的开发。

分别校验用户身份、调用方服务身份和资源权限，禁止直接采信客户端提供的用户 ID、角色或追踪头。访问日志不记录凭据、请求或响应正文、原始查询串。详见[身份与数据边界](architecture.md#身份与数据边界)和[访问日志](observability.md)。

## 开发命令

| 场景 | 命令 |
| --- | --- |
| 查看命令和检查本机开发环境 | `make help`、`make doctor`。缺少 [AI 参考资料](ai-development.md)时仅提示 |
| 修改单个 HTTP 入口 | `make gen-api APP=admin` 或 `make gen-api APP=app`，再执行 `make gen-web` |
| 修改单个 RPC | `make gen-rpc DOMAIN=system` 或 `make gen-rpc DOMAIN=member` |
| 新增页面组件或更新接口文档 | `make gen-web` 生成页面组件清单、Swagger 2、OpenAPI 3 和 TypeScript 类型 |
| 维护目录、页面和按钮 | 在后台[菜单管理](authorization.md#菜单管理)配置，在角色管理授权 |
| 生成全部契约和资源 | `make gen`，审查变更后运行 `make verify-gen` |

[生成脚本](../../scripts/gen.sh) 按 `go list -m` 读取当前模块，统一使用 `--style go_zero` 和[本地模板](../../templates/goctl/README.md)。同一仓库更换导入路径用 [make new](../../README.md#使用自己的-go-module)。新增领域时，`go_package` 填写对应 pb 包的完整导入路径。以下命令可核对 system 的实际值。

```bash
go list -m
go list -f '{{.ImportPath}}' ./services/system/rpc/pb
grep '^option go_package' services/system/rpc/system.proto
```

接口变化先修改 `.api` 或 `.proto`，再运行对应的生成命令。按[文件所有权](directory-structure.md#生成文件的所有权)保留手写实现，派生文件由生成器更新并纳入版本控制。只改业务逻辑无需重新生成。

修改工具、契约或模板后执行 `make verify-gen`。它在临时副本中检查重复生成结果是否一致，并用新增契约验证手写实现能保留和编译。

## HTTP 契约

- [管理端](../../apps/admin/api/README.md)使用 `/admin-api/v1`，[C 端](../../apps/app/api/README.md)使用 `/api/v1`。将子契约导入入口 `.api`，用 `@server` 的 group 划分 handler 和 logic。
- `.api` 定义完整 JSON 响应 `{code,message,data,traceId}`，handler 直接返回该结构，避免重复包裹。错误响应的 `data` 为 `null`，OpenAPI 用 `components.responses.Error` 复用错误定义。文件流和健康探测使用各自的协议。
- ID 用十进制字符串，时间用 UTC RFC3339，金额用整数最小单位或十进制定点字符串并标明币种。列表返回 `items`、`total`、`page`、`pageSize`，空数组用 `[]`。
- 查询成功通常返回 200，创建返回 201，异步受理返回 202。更新时按契约传入最新的 `revision`。冲突时重新读取，写请求不自动重放。请求与响应示例见[会员调用](member-module.md#本地调用)。

### 错误处理

| 情况 | HTTP | gRPC |
| --- | --- | --- |
| 参数不合法 | 400 | InvalidArgument |
| 未认证、会话撤销 | 401 | Unauthenticated |
| 没有权限 | 403 | PermissionDenied |
| 资源不存在 | 404 | NotFound |
| 重复创建、状态冲突 | 409 | AlreadyExists / FailedPrecondition / Aborted |
| 限流 | 429 | ResourceExhausted |
| 依赖不可用 | 503 | Unavailable |
| 超时 | 504 | DeadlineExceeded |
| 请求取消 | 408 | Canceled |
| 未知内部错误 | 500 | Internal |

[pkg/xerr](../../pkg/xerr/error.go) 把 gRPC status 映射为稳定的 HTTP 状态、`100xxx` 错误码和公开消息，例如 `Aborted` 映射为 `409 / 100409`。不要将数据库或 RPC 原始错误直接传给客户端。调用链定位见[可观测性](observability.md)。

API 检查类型、必填、长度和范围。application 检查状态、唯一性、权限与数据归属。若使用 validator 标签，必须接入实际执行路径，不能只写标签。幂等键、唯一约束和事务共同处理重复写请求，禁止仅凭前端按钮禁用保证幂等。

## RPC 与依赖装配

一个领域 proto 对应一个 service，例如 `System`，package 为 `goseed.system.v1`。消息字段编号不重用，删除字段使用 reserved。新增字段优先保持向后兼容。跨服务滚动升级先兼容旧调用方，再切换调用方。

RPC 方法按业务用例命名，避免 `Execute(action, json)` 形式。只暴露用例需要的数据，不返回 GORM 结构。API 与 worker 传入原有 context，取消与 deadline 继续向数据库、Redis 和下游传递。

装配在每个进程的 `NewServiceContext` 完成，可以调用共享的资源构造函数。业务代码只接收依赖，不负责打开连接。测试用小范围接口或 fake 替换依赖，不引入运行时服务定位器。

## 数据库与任务

迁移文件名以五位版本号开头，例如 `00012_setting_dictionary.sql`，一经发布不能修改已执行的迁移，修复通过新迁移完成。默认主键使用领域内唯一的 BIGINT。若业务需要跨域全局 ID，再选择专门方案。

repository 接口接收 context，分页、排序字段使用白名单。软删除按业务决定，不给所有表强制增加软删除。事务由 application 持有，外部 RPC 和慢任务不在长时间数据库事务中执行。

[任务注册清单](../../services/internal/jobs/registry.go)集中组装各领域入口。已有领域添加任务时，先在该领域声明版本化类型和处理函数，见[扩展与验证](files-and-tasks.md#扩展与验证)。先发布支持新消息的 worker，再启用对应生产者和调度来源。

任务消费者必须验证 payload 版本和必要字段，对可重试和永久失败分类。任务成功的依据是业务状态已经完成，而不只是 handler 返回 nil。重试耗尽的任务保留状态与原因，并提供带权限与审计的重试途径。创建外部副作用时，使用稳定幂等键或业务状态机。

## 管理端

使用[共享 HTTP 客户端](../../web/admin/src/lib/http.ts)和生成类型。列表沿用[管理端界面规范](admin-ui.md)中的共享组件与请求状态管理，避免切换页面或账号后旧响应覆盖新状态。新增页面同步更新[组件白名单与权限](authorization.md#菜单管理)。会话恢复和刷新策略见[浏览器行为](authentication.md#浏览器行为)。

## 验证要求

文档变更核对链接、命令、接口示例和目录。业务开发完成后执行 `make check test build`，核对响应、错误码和接口文档。Go 改动先用 `gofmt` 格式化，依赖变化时执行 `go mod tidy`，涉及并发时补充 `go test -race ./pkg/... ./apps/... ./services/...`。

外部依赖测试在开发或隔离环境运行，避免在生产数据上执行会创建测试记录或中断进程的用例。部署或升级前查看[部署指南](deployment.md)。

| 验证入口 | 所需环境与覆盖范围 |
| --- | --- |
| `make check` | 工具链和 Web 依赖。资源声明、格式、模块边界、文档链接、vet、前端类型及格式、重复生成 |
| `make test` | Python 脚本、Go 单元测试与前端回归。无需运行中的业务服务，完整模块替换测试需要固定生成器 |
| `make build` | 六个服务和 probe 输出到 `bin/`，管理端输出到 `web/admin/dist/` |
| `make test-ui` | `make browser-tools` 安装项目内浏览器后，构建管理端并使用模拟接口验证交互 |
| `make test-deployment` | 本机 Docker，使用独立临时项目验证新装、保留数据、故障回退及备份恢复 |
| `make acceptance` | 按[发版基线](release.md#发版基线)串行执行检查、测试、构建、浏览器验收和真实部署演练 |
| `make smoke` | 已运行的 API、RPC、任务进程及其依赖，核对响应和就绪状态 |
| `make test-auth`、`make test-rbac`、`make test-member` | 先完成本版开发环境初始化和迁移。认证、角色与会员用例分别使用临时库，覆盖会话、权限与任务、会员并发与事务 |
| `make auth-smoke`、`make rbac-smoke`、`make member-smoke` | 需要运行中的本版 API 和服务，创建测试账号或业务记录。权限检查还会触发上传、导出及重试 |
| `make test-storage` | 本地与 S3 协议检查，独立 S3 实例为[可选项](files-and-tasks.md#扩展与验证) |
| `make test-runtime` | Go 和 Docker，验证 Distroless 运行镜像、时区、权限与 probe |
| `make test-observability` | 独立临时 Compose 项目，覆盖采样、隐私和退出行为 |
| `make observability-smoke` | 已通过 `make observability-up` 启动的观测栈和完整业务链路，使用默认基础采样率 |
| `make test-task-recovery` | 独立临时 Compose 项目，启动双 worker、双 scheduler，验证依赖故障、执行中断与租约接管 |
