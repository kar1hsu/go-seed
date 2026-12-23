# member 领域

会员账号、资料、会话和变更事件使用独立数据库。[会员样板](../../docs/framework/member-module.md)提供 HTTP 调用示例和会话规则。[新增模块教程](../../docs/framework/new-module-guide.md)给出从契约到页面的文件对照。

| 代码入口 | 职责 |
| --- | --- |
| [account](internal/application/account/) | 注册、登录、刷新、退出、改密和个人资料 |
| [management](internal/application/management/) | 后台列表、详情、启停和跨域授权 |
| [repository](internal/repository/) · [model](internal/model/) | GORM 查询、锁、事务和事件 |
| [迁移命令](cmd/member/) · [SQL](migrations/) | 显式升级会员数据库 |
| [权限声明](resources/permissions.yaml) | 后台会员管理权限 |

## RPC 调用范围

[member.proto](rpc/member.proto) 定义服务和消息。[ServiceContext](rpc/internal/svc/service_context.go) 装配数据库、Redis、system RPC 和会员用例。

| 方法 | 调用服务 | 用户身份 / 权限 |
| --- | --- | --- |
| Register / Login | app-api | 无会员会话。通过 system 的 `GetMemberRateLimits` 读取最新限额，按可信 IP 使用 Redis 限流 |
| Refresh / Logout | app-api | 验证 refresh token 摘要与会话 |
| Current / UpdateProfile / ChangePassword | app-api | 验证会员 JWT 与数据库会话 |
| ListUsers / GetUser | admin-api | system CheckAccess 校验 `member.user.read` |
| SetUserStatus | admin-api | system CheckAccess 校验 `member.user.update_status` |
| CheckReady | 两个 API 与健康探针 | 检查 MySQL、Redis 和 system-rpc |

服务身份由 `pkg/rpcx` 验证。后台操作先由 member 选择固定权限键，通过 [system](../system/README.md#rpc-调用范围) 获取可信管理员 ID，再进入本地事务。HTTP 传入的管理员 ID 和角色不能作为授权依据。

## 运行与验证

[配置](rpc/etc/member.yaml)使用 `MEMBER_*` 变量。`make infra-up` 在本版开发 MySQL 中准备独立库与账号，`make migrate` 执行迁移。本机启动见[本地开发](../../README.md#本地开发)，Compose 内使用 `member-rpc:9002`。

```bash
bin/probe -rpc 127.0.0.1:19002 -domain member -ready
make test-member
make member-smoke
```

`make test-member` 使用临时测试库，`make member-smoke` 验证运行中的两套 API 和 RPC。
