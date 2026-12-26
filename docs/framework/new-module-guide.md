# 用会员样板开发新模块

**简体中文** · [English](new-module-guide.en.md)

## 先确定数据归属

如果只是扩展会员资料，在 `services/member` 内增加字段和用例，不创建新 RPC。如果是生命周期和数据所有权独立的新领域，才建立 `services/<domain>`。C 端身份仍由 member 管理，管理员权限仍由 system 管理。其他领域不得直接读取这两个库。

## 在现有领域增加功能

以调整后台会员筛选字段为例，先检查 [users.api](../../apps/admin/api/desc/member/users.api) 与 [member.proto](../../services/member/rpc/member.proto) 中的查询结构，确认字段由接口接受、用例校验、仓储实现，再同步 [会员页面](../../web/admin/src/features/member/users/MembersPage.vue) 的输入与调用。只改筛选条件时，无需增加新进程或重新创建项目。

新增管理页面还要注册权限、菜单和组件。按实际改动选择以下命令。

```bash
make gen-api APP=admin       # 修改管理 HTTP 契约后
make gen-rpc DOMAIN=member   # 修改会员 RPC 契约后
make gen-web                 # 更新 HTTP 类型、文档与页面组件清单
make check test build
```

有新 SQL 时执行 `make migrate`。部署新组件和服务后，在[菜单管理](authorization.md#菜单管理)新增菜单与按钮，再到角色管理授权。容器环境参考[升级流程](deployment.md#已有环境升级)。

## 文件对照

| 开发内容 | 可参考的实际文件 |
| --- | --- |
| HTTP 契约与公开/管理 DTO 区分 | [C 端契约](../../apps/app/api/desc/member/auth.api)、[后台契约](../../apps/admin/api/desc/member/users.api) |
| RPC 用例契约 | [member.proto](../../services/member/rpc/member.proto) |
| 业务规则、授权与事务 | [会员用例](../../services/member/internal/application/account/profile.go)、[后台用例](../../services/member/internal/application/management/service.go) |
| GORM 查询、锁、分页快照 | [repository](../../services/member/internal/repository/users.go) |
| 版本迁移 | [SQL](../../services/member/migrations/00001_member_users.sql)、[显式命令](../../services/member/cmd/member/main.go) |
| 依赖装配与跨域适配 | [ServiceContext](../../services/member/rpc/internal/svc/service_context.go) |
| 领域权限与接口映射 | [权限常量](../../services/member/resources/catalog.go)、[后台契约](../../apps/admin/api/desc/member/users.api)、[C 端契约](../../apps/app/api/desc/app.api) |
| 后台 feature | [页面](../../web/admin/src/features/member/users/MembersPage.vue)、[请求适配](../../web/admin/src/features/member/users/api.ts) |
| C 端独立 client | [member-client.ts](../../web/admin/src/api/member-client.ts) |
| 并发/故障回滚与真实接口测试 | [领域测试](../../services/member/internal/application/account/service_integration_test.go)、[HTTP 测试](../../services/member/internal/application/account/http_integration_test.go) |

## 需要独立领域时

1. 写出数据所有者、允许操作、状态变化和幂等规则。明确管理员操作与 C 端操作的身份来源、数据范围。不能信任请求 body 的 user ID 或 permission。
2. 新领域只建立需要的 `rpc/internal`、领域 `internal/application|repository|model`、`migrations` 和 `resources`。保留根目录一个 go.mod，不创建空 worker、scheduler 或通用 CRUD 基类。
3. 先写 `.api` / `.proto`，分别定义公开 DTO 与管理 DTO。把 HTTP 契约导入入口 `.api`，在每条路由的 `@doc` 声明 `permission` 或 `access`。ID 用字符串。revision 用不透明版本值。不要直接返回 GORM 实体。
4. 把新领域加入 `scripts/gen.sh` 的默认列表和校验白名单。用 `make gen-api` 生成 HTTP 入口，再用 `make gen-rpc DOMAIN=member` 这样的命令生成 RPC，替换为实际领域名。初始 logic、handler、ServiceContext 可以实现，pb/client/server/routes/types 通过生成维护。
5. 实现应用层和仓储。管理操作由用例固定权限键，经 system CheckAccess 获取可信 actor ID。system 的 `DomainCallers` 为新服务配置独立凭证与精确权限前缀，不能授予 `system.` 范围。C 端其他领域的用户会话查询需先设计 member 公开授权契约，不能借用管理员 CheckAccess。
6. 在本领域事务内修改业务数据和审计/可靠任务。参考 member 的单行锁与 revision。需要异步执行时，在领域内创建 `jobs/` 并接入[统一任务注册](files-and-tasks.md#扩展与验证)。事务只覆盖本领域数据。
7. 添加独立数据库账号、显式迁移命令、启动配置与健康检查。同步 `.env.example`、初始化脚本、`scripts/env.py` 的进程配置映射、Makefile、`scripts/dev.py`、Compose 和 Dockerfile。本地配置只追加缺省值，不覆盖已有密码。
8. 在领域用例检查固定的操作权限，例如 `member.user.read`。发布 `*Page.vue` 组件后，在菜单管理中配置页面路径、组件与同名权限标识，在页面下新增操作按钮，例如 `member.user.update_status`。在角色管理中显式授权并测试越权拒绝。
9. 前端按 `features/<domain>/<resource>` 组织，只依赖共享组件/工具与生成的 HTTP 类型。按钮权限只控制交互，后端继续执行最终授权。复制列表时保留请求序号和卸载防护，详情和提交错误可重试，冲突要重新读取。
10. 添加有意义的越权、并发和故障测试。运行 `make check test build`、对应领域集成测试及 HTTP smoke。`make verify-gen` 验证新增契约不会覆盖手写实现。最后补齐服务 README、调用示例和当前限制。

新字段只需新增迁移并修改契约/实体/用例/页面，不改已经执行过的迁移。领域命名、环境变量、端口和服务凭证逐项检查，禁止在原目录上进行全仓库字符串替换。
