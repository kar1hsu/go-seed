# system 领域

[system-rpc](rpc/system.go) 管理管理员、权限、菜单、配置、文件、任务和审计。[ServiceContext](rpc/internal/svc/service_context.go) 装配依赖，可复用业务规则放在 [application](internal/application/)。

## RPC 调用范围

[system.proto](rpc/system.proto) 定义 `goseed.system.v1.System`。除公共探测、跨域授权和会员限额查询外，以下方法仅接受 admin-api 的服务凭证。涉及用户操作时，用例复核原始令牌、会话、当前权限与目标范围。

| 场景 | 方法 |
| --- | --- |
| 探测 | `Ping` 返回服务名、版本和 UTC 时间。`CheckReady` 验证 MySQL 和 Redis |
| 会员限额 | `GetMemberRateLimits` 仅允许 member-rpc 读取[注册和登录限额](../../docs/framework/system-settings.md#默认配置) |
| 跨域授权 | `CheckAccess` 允许 member-rpc 查询 `member.` 范围内的权限并获取可信管理员身份 |
| [认证](../../docs/framework/authentication.md) | `AdminLogin`、`AdminRefresh`、`AdminLogout`、`AdminCurrent`、`AdminChangePassword` |
| 管理员 | `ListAdministrators`、`CreateAdministrator`、`UpdateAdministrator`、`AssignAdministratorRoles` |
| 角色和权限 | `ListRoles`、`CreateRole`、`UpdateRole`、`GrantRole`、`DeleteRole`、`ListPermissions` |
| 菜单与按钮 | `GetMenuTree`、`CreateMenu`、`UpdateMenu`、`DeleteMenu` |
| 审计查询 | `ListAuditLogs`、`GetAuditLog`。写入随业务事务完成 |
| 字典 | `ListDictionaries`、`GetDictionary`、`CreateDictionary`、`UpdateDictionary`、`DeleteDictionary` |
| 系统配置 | `ListSettings`、`CreateSetting`、`UpdateSetting`、`DeleteSetting` |
| 私有文件 | `ListFiles`、`CreateFile`、`AuthorizeFileUpload`、`CompleteFileUpload`、`DownloadFile`、`DeleteFile` |
| 任务 | `ListTasks`、`ExportDictionaries`、`RetryTask` |
| [定时计划](../../docs/framework/files-and-tasks.md#定时调度与生命周期) | `ListSchedules`、`CreateSchedule`、`UpdateSchedule`、`DeleteSchedule`、`RunSchedule` |

文件传输响应中的对象键仅供 admin-api 访问存储，禁止返回浏览器。错误码见[开发约定](../../docs/framework/development-guide.md#错误处理)。

## 任务注册

[worker 注册函数](jobs/worker.go)连接 outbox 和 `system.execute.v1` 消息处理器。字典导出、文件删除与清理任务的处理函数在[任务注册表](internal/application/jobs/registry.go)中声明。

[调度注册函数](jobs/scheduler.go)扫描 MySQL 到期计划，在 Redis 时段锁内登记任务与 outbox。后台可选的定时任务类型也由任务注册表定义。两个进程由[统一入口](../internal/jobs/registry.go)组装，运行时无需连接 system-rpc。

## 运行与检查

按[本地开发](../../README.md#本地开发)启动。RPC 在 Compose 内使用 `system-rpc:9001`。本机配置见 [RPC](rpc/etc/system.yaml)、[worker](../worker/etc/worker.yaml) 和 [scheduler](../scheduler/etc/scheduler.yaml)。

```bash
bin/probe -rpc 127.0.0.1:19001 -ready
curl -fsS http://127.0.0.1:19201/readyz
curl -fsS http://127.0.0.1:19202/readyz
```

`make smoke` 验证 Compose 运行中的进程。使用 `go test ./services/system/... ./services/worker/... ./services/scheduler/... ./pkg/taskx/...` 执行包测试，真实依赖与 HTTP 验证见[测试清单](../../docs/framework/development-guide.md#验证要求)。

## 代码与变更入口

| 任务 | 位置和说明 |
| --- | --- |
| 认证、授权 | [auth](internal/application/auth/) · [Casbin 快照](internal/authorization/) · [角色与菜单](../../docs/framework/authorization.md) |
| 管理操作 | [management](internal/application/management/) · [字典与配置](../../docs/framework/system-settings.md) · [事务审计](../../docs/framework/operation-audit.md) |
| 异步处理 | [jobs](internal/application/jobs/) · [任务定义](internal/task/task.go) · [执行与恢复](../../docs/framework/files-and-tasks.md) |
| 数据结构及命令 | [迁移](migrations/) · [领域命令](cmd/system/main.go) · [管理员初始化](../../docs/framework/authentication.md#初始化) |
