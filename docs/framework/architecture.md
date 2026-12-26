# 系统架构

**简体中文** · [English](architecture.en.md)

六个 Go 进程共用一个 [Go module](../../go.mod)。HTTP 层适配协议，业务规则、数据和事务由所属领域维护。代码位置见[目录规范](directory-structure.md)。

## 系统视图

```mermaid
flowchart TB
  Admin[浏览器] --> Edge[gateway]
  App[C 端调用方] --> Edge
  Edge -->|页面与静态资源| Web[admin-web]
  Edge -->|/admin-api/| AdminAPI[admin-api]
  Edge -->|/api/| AppAPI[app-api]
  AdminAPI --> System[system-rpc]
  AdminAPI --> Member[member-rpc]
  AppAPI --> Member
  AppAPI -->|Ping 和就绪检查| System
  Member -->|授权、会员限额与就绪检查| System
  Member --> MemberDB[(member 数据库)]
  Member --> Cache[(Redis)]
  System --> Cache
  System --> SystemDB[(system 数据库)]
  AdminAPI -->|文件流| Store[私有文件存储]
  System -->|校验对象| Store
  Worker[worker] --> Store
  Worker -->|领取任务与 outbox| SystemDB
  Scheduler[scheduler] -->|调度锁| Cache
  Scheduler -->|计划游标与任务登记| SystemDB
  Worker -->|发布确认| Queue[(RabbitMQ)]
  Queue -->|业务消息| Worker
```

[网关](../../deploy/nginx/default.conf)统一接收同源请求。后台默认挂载在 `/admin/`，可通过 `ADMIN_WEB_PATH` 调整。页面和静态资源由独立内网的 [admin-web](../../deploy/nginx/admin-web.conf) 提供，更新 Vue 可[独立发布](deployment.md#仅发布后台页面)。两套 API 使用服务地址连接 RPC。默认 Compose 通过 Docker DNS 查找容器，无需 etcd。

API 的 `/healthz` 检查进程，`/readyz` 检查下游依赖，停机时提前返回 503。system 检查管理员初始化状态，member 检查会员表和会员限额读取。Ping 验证 RPC 连通性，完整迁移版本由启动流程另行核对。

## 服务边界

| 进程 | 职责 | 依赖 |
| --- | --- | --- |
| gateway | 分流同源请求、设置响应头、记录访问日志 | admin-web、admin-api、app-api |
| admin-web | 提供 Vue 页面、静态资源及前端路由回退 | 只读挂载的前端版本目录 |
| [admin-api](../../apps/admin/api/README.md) | 管理员入口、会话 Cookie、后台接口、授权后的文件流 | system 与 member RPC、文件存储 |
| [app-api](../../apps/app/api/README.md) | 会员注册登录、个人资料、会话与基础探测 | member RPC、system 探测 |
| [system-rpc](../../services/system/README.md#rpc-调用范围) | 管理员、策略、菜单、审计、字典、配置、文件和任务 | system 数据库、Redis、存储 |
| [member-rpc](../../services/member/README.md#rpc-调用范围) | 会员身份、会话、后台管理与本域变更事件 | member 数据库、Redis、system 授权与限额 RPC |
| [worker](../../services/worker/main.go) | 扫描 outbox、消费任务、导出、删除和清理 | system 数据库、RabbitMQ、存储 |
| [scheduler](../../services/scheduler/main.go) | 按五段 Cron 登记到期计划 | system 数据库、Redis 锁 |

新增服务前先明确数据所有权与生命周期，见[新增模块教程](new-module-guide.md)。

## 代码分层

同步请求和异步处理在领域用例层复用业务规则。scheduler 负责触发到期任务，worker 负责执行。两者分别从[统一注册入口](../../services/internal/jobs/registry.go)取得调度来源和消费处理器。

```text
HTTP handler → API logic → RPC client → RPC server → RPC logic ─┐
                                                               ├→ application → repository → MySQL
worker → services/internal/jobs → services/<领域>/jobs ──────────┘
```

- **handler/server**：处理协议输入输出，保持生成结构稳定。
- **API logic**：DTO 转换、有限的接口聚合、错误映射，不执行数据库事务。
- **RPC logic**：调用 application、转换协议类型，不承载可复用的领域规则。
- **application**：一个业务用例的规则、授权、事务及任务协调。同时供 RPC 与 worker 使用。
- **repository/model**：查询、持久化和 GORM 映射，只属于一个领域。
- **ServiceContext**：每个进程的依赖装配入口。资源按需创建，通过构造函数注入，不使用 `app.DB`、全局 Enforcer 等可变单例。

简单 CRUD 直接实现 application 方法，不额外增加一组没有行为的 domain、manager、service 转发层。仓储接口按实际调用需要定义，不要求每张表都配通用 Repository 接口。

## 身份与数据边界

- [管理员认证](authentication.md)由 system 签发令牌，[会员认证](member-module.md#身份与会话)由 member 签发。API 验签后使用服务凭证调用 RPC，同时传递原始令牌。RPC 在主库核对账号、会话和版本，按用例做最终授权。
- system 按当前策略版本使用 [Casbin 快照](authorization.md#一致性与撤销)。member 的后台用例调用 system 的 `CheckAccess`，再检查本域数据。隐藏菜单只改变导航。
- 每个领域使用独立的 MySQL 数据库、账号和 goose 迁移。跨域仅传业务 ID，不建立跨库外键或执行跨域 Join。API/RPC 通过公开契约组合数据，GORM 事务只覆盖本领域写入。
- [字典和配置](system-settings.md)存放普通业务参数、会员限额和操作日志保留天数。进程从环境读取凭据、端口、时区和日志选项。Redis 用于限流和调度锁。数据库唯一键与事务保证最终的任务去重。

## 异步任务与审计

[调度进程](../../services/scheduler/main.go)和[消费进程](../../services/worker/main.go)可以独立构建、启动与发布。[统一注册入口](../../services/internal/jobs/registry.go)按进程组装领域模块。调度负责发起任务，消费负责执行任务。系统领域仍持有相关数据表和业务事务，其他领域通过各自的 `jobs` 入口接入。

1. 文件删除、字典导出等可靠任务与 `task_outbox` 在 system 数据库的本地事务中登记。worker 扫描到期记录并发布 `system.execute.v1`，只传任务 ID 与 generation。
2. worker 从数据库加载发起者和任务，按任务类型检查授权与状态，领取执行租约。业务以至少一次投递为前提，使用唯一键、条件更新、不可覆盖的对象写入和幂等删除处理重复消息。
3. scheduler 扫描到期计划，用 robfig/cron 计算下次时间。获得 Redis 锁后在事务中复查计划、创建任务与 outbox 并推进游标。RabbitMQ 的发布与消费由 worker 处理。
4. 任务中心提供执行记录和受权限控制的失败重试。租约、投递和异常恢复细节见[文件与任务](files-and-tasks.md)。

[操作日志](operation-audit.md)与对应的 system 变更同事务提交。会员事件写入 member 本地表，由会员详情读取。两个领域各自负责审计，访问日志用于链路排查。

## 文件与部署

`admin-api` 在授权后直连私有存储传输文件，`system-rpc` 校验对象和归属，`worker` 导出和清理。三者必须看到同一个卷或 S3 bucket，RPC 只传元数据。

[Compose](deployment.md) 通过网关提供后台和 HTTP API，RPC 仅在内部网络通信。[生产部署](production.md)要求 HTTPS 和受验证的 RPC TLS。[日志与链路](observability.md)说明如何用 Trace ID 关联 API、RPC 和数据库故障。
