# admin-api

面向管理后台，处理管理员身份、系统管理、私有文件与后台会员操作。通过 system 和 member 的公开 RPC 客户端调用领域用例。文件内容按授权结果直接在 API 和私有存储之间传输。此进程不直接访问业务表。

[契约入口](desc/admin.api) · [路由声明](resources/endpoints.yaml) · [OpenAPI 3](../../../docs/openapi/admin.openapi.json)

## 管理端接口索引

下面的路径相对 `/admin-api/v1`。登录、刷新和退出使用认证流程，其他管理操作根据路由验证 Bearer token 和权限。所有写操作携带 `X-CSRF: 1`。

| 路径 | 用途 | 请求定义 |
| --- | --- | --- |
| `/auth/*` | 登录、刷新、退出、当前管理员、改密 | [认证](desc/auth/auth.api) |
| `/system/administrators`、`/system/roles`、`/system/permissions` | 账号、角色、权限目录 | [管理](desc/system/management.api) |
| `/system/menus` | 查询与保存菜单布局 | [菜单](desc/system/menu.api) |
| `/system/audit-logs` | 操作日志列表与详情 | [审计](desc/system/audit.api) |
| `/system/dictionaries`、`/system/settings` | 字典、单选配置与引用保护 | [配置](desc/system/settings.api) |
| `/system/files`、`/system/tasks` | 文件上传下载、删除、导出和重试 | [文件与任务](desc/system/files.api) |
| `/system/schedules` | 计划管理、手动执行和补跑策略 | [定时任务](desc/system/schedules.api) |
| `/member/users` | 查询会员、详情与启停 | [后台会员](desc/member/users.api) |

[刷新与撤销](../../../docs/framework/authentication.md) · [角色与菜单](../../../docs/framework/authorization.md) · [文件流](../../../docs/framework/files-and-tasks.md) · [后台源码](../../../web/admin/README.md)

## 运行与探测

从仓库根目录按[本地开发](../../../README.md#本地开发)准备 `.env`、迁移和依赖，运行 `make dev`。完整容器模式使用 [8088 网关](http://127.0.0.1:8088/admin-api/v1/system/ping) 和相同的 `/admin-api/v1` 路由前缀。下列命令直连本机 API。

```bash
curl -fsS http://127.0.0.1:8081/healthz
curl -fsS http://127.0.0.1:8081/readyz
curl -fsS http://127.0.0.1:8081/admin-api/v1/system/ping
```

`/healthz` 只检查进程。`/readyz` 依次检查 system 与 member RPC 及其依赖，成功返回 HTTP 200，不可用返回 503。业务 Ping 只探测 system RPC。配置见 [etc/admin-api.yaml](etc/admin-api.yaml)。默认 HTTP 超时 3 秒，system RPC 2 秒，member RPC 3 秒。文件传输使用单独的[超时与大小限制](../../../docs/framework/files-and-tasks.md#文件上传与下载)。

接口错误按[统一映射](../../../docs/framework/development-guide.md#错误处理)返回，用响应中的 `traceId` [关联日志](../../../docs/framework/observability.md#从一次失败请求定位原因)。运行 `go test ./apps/admin/api/...` 检查当前入口，真实环境用 `make auth-smoke rbac-smoke member-smoke` 验证。
