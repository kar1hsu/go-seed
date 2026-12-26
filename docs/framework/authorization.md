# 角色授权与菜单

**简体中文** · [English](authorization.en.md)

「菜单管理」维护目录、页面和按钮。「角色管理」分配页面和操作权限。「管理员管理」把角色分配给账号。变更记录见[操作日志](operation-audit.md)。

## 初始化与升级

首次部署由 system 迁移创建菜单表并写入[初始菜单和依赖](../../services/system/migrations/00015_seed_menus.sql)。`make bootstrap` 或 `make compose-bootstrap` 初始化超级管理员。已有环境按[升级指南](deployment.md#已有环境升级)迁移原有布局和角色授权。重建、启动及再次运行迁移不会重置后台维护的菜单。

`bootstrap` 不修改已有密码。`policy_states.bootstrapped` 记录首次超级管理员初始化，后续执行不会恢复被移除的角色。没有可用超级管理员时应排查变更，通过受控运维恢复，不能依赖重复 bootstrap 提权。

新增菜单和按钮不会自动授予普通角色。内置 `super_admin` 始终拥有全部生效的权限。它不可改名、停用、删除或编辑权限。新增超级管理员只允许现有超级管理员分配此角色。不能停用自己，也不能移除或停用最后一个启用的超级管理员，领域禁用命令遵守同样规则。

## 权限与契约

以下是账号、角色与菜单的权限。字典和配置、文件和任务、会员分别见[配置权限](system-settings.md#接口与权限)、[任务与文件](files-and-tasks.md)和[会员样板](member-module.md)。

| 权限键 | 页面/操作 |
| --- | --- |
| `system.user.read` | 管理员菜单、列表 |
| `system.user.create` | 新增管理员 |
| `system.user.update` | 修改姓名、启用/停用 |
| `system.user.assign_role` | 分配角色，同时需要 `system.role.read` |
| `system.menu.read` | 查看菜单树 |
| `system.menu.create` | 新增目录、菜单或按钮 |
| `system.menu.update` | 编辑名称、图标、顺序、显隐及同等启用状态下的页面分组 |
| `system.menu.manage` | 允许编辑路径、组件、权限标识与启停，同时需要 `system.menu.update` |
| `system.menu.delete` | 删除未被引用的自定义叶子节点 |
| `system.role.read` | 角色菜单、角色列表、权限目录 |
| `system.role.create` | 新增角色 |
| `system.role.update` | 修改名称/说明、启用/停用 |
| `system.role.grant` | 设置菜单、按钮权限 |
| `system.role.delete` | 删除未分配给成员的角色 |

按钮权限依赖对应菜单读取权限，前端自动补齐依赖，服务端拒绝缺失依赖的授权请求。普通管理员不能授予自己没有的权限，也不能操作权限超过自己的角色或账户。禁用角色的潜在权限仍参与范围判断。普通管理员不能修改自己的角色关联。页面中的 `manageable`、`assignable` 只辅助交互，保存时服务端重新检查。

### 菜单管理

1. 打开「系统管理 → 菜单管理」，新建目录，填写名称、图标和排序。排序值越小越靠前。图标可按名称或常用中文关键词搜索。
2. 在目录下新增菜单，选择已发布的页面组件，填写站内路径和唯一权限标识。例如 `/reports/daily` 与 `report.daily.read`。站内路径不含部署前缀 `/admin`。
3. 在菜单下添加按钮，例如 `report.daily.export`。按钮继承页面读取要求，不填写路径或组件。展开菜单可查看操作，搜索支持名称、路径和权限标识。
4. 在「角色管理」勾选页面与操作。保存后侧栏、面包屑和已打开的页签跟随当前账号的导航更新。角色授权保存在数据库中，修改排序或名称不改变已有授权。

隐藏目录或页面只收起导航入口，已获授权的账号仍可通过地址访问。停用会同时使下级节点和依赖它的权限失效，保留已有授权。再次启用前请核对这些授权。内置页面和按钮不可删除或重新绑定，工作台、账号安全与维护授权所需的核心节点不能停用。删除自定义节点前先解除角色引用和依赖，再从子节点开始删除。

开发新功能时，在 [features](../../web/admin/src/features/) 下添加 `*Page.vue`。执行 `make gen-web` 生成[组件清单](../../services/system/resources/components.generated.json)，发布 system-rpc 和管理端，再在后台配置菜单。复用内置业务页面也需要原页面权限。页面和图标只能从已发布的清单中选择。更新图标依赖后也要运行 `make gen-web`，将[图标清单](../../services/system/resources/icons.generated.json)随 system-rpc 一起发布，再更新后台。

[HTTP 契约](../../apps/admin/api/desc/system/menu.api)的 `@doc` 声明接口所需的 `permission` 或身份要求 `access`。生成脚本核对路由与中间件并输出接口文档。领域用例根据操作检查权限，前端根据当前授权显示按钮。新增一个按钮标识不会自动实现接口或业务行为。开发示例见[模块指南](new-module-guide.md)。

## 管理接口

HTTP 前缀 `/admin-api/v1/system`，所有管理接口要求管理员 Bearer token。写操作另要求 `X-CSRF: 1` 和同源策略。

| 方法/路径 | 行为 |
| --- | --- |
| GET / POST `/menus` | 查询菜单树 / 新增节点，创建成功为 201 |
| PUT `/menus/{id}` | 编辑一个节点 |
| DELETE `/menus/{id}?revision=...` | 删除一个节点 |
| GET / POST `/administrators` | 筛选分页 / 新增，创建成功为 201 |
| PATCH `/administrators/{id}` | 姓名与状态 |
| PUT `/administrators/{id}/roles` | 替换关联角色 |
| GET / POST `/roles` | 筛选分页 / 新增，创建成功为 201 |
| PATCH `/roles/{id}` | 名称、说明与状态 |
| PUT `/roles/{id}/permissions` | 替换角色权限 |
| DELETE `/roles/{id}?revision=...` | 删除未使用的角色 |
| GET `/permissions` | 角色授权使用的菜单、按钮、依赖、生效状态和树版本 |

菜单写入使用树的 `revision`，返回更新后的完整树。保存角色授权时同时传角色的 `revision` 与授权树的 `menuRevision`。任一版本过期均返回 409。

ID 为十进制字符串。列表默认 `page=1&pageSize=20&enabled=all`，每页最多 100。`enabled` 支持 all/enabled/disabled，关键词最多 64 字。更新、授权、删除必须携带列表记录的 `revision`。冲突返回 409，重新加载后再操作，不自动覆盖其他人的变更。goctl 对 DELETE 的 form 标签输出 formData，生成脚本按 httpx 实际查询参数行为归一化为 OpenAPI query。

账号为 3–32 位小写 ASCII 字符，以字母开头，可含数字、点、下划线和短横线。初始密码至少 8 个字符，最多 72 字节。新账号默认无角色，创建后显式分配。当前不提供管理员硬删除和替其他人重置密码，用户可以在账户安全页自行改密。

## 一致性与撤销

`menus` 保存节点和权限标识，`menu_dependencies` 保存额外依赖。`role_menus` 通过稳定的节点 ID 关联 `roles`，`admin_roles` 关联管理员与角色。管理员请求每次用一条主库查询校验账号、会话和 token version，同时读取 `policy_states.version`。每个进程在对应版本的 Casbin 快照内按管理员 ID 缓存角色与权限，版本变化后重新计算。缓存不保存账号和会话，退出、禁用或修改密码后仍会在下一次请求时校验。关系和版本从同一个可重复读事务快照加载，多实例无需依赖通知才发现更新。主库或策略加载失败返回不可用，不用旧缓存放行。

所有角色和权限写操作先锁定策略状态行，在同一事务更新关系与版本。并发变更因此串行化，也保护最后一个超级管理员。禁用账户撤销全部会话，重新启用不会恢复旧 token。撤销提交后启动的新授权检查立即生效，已通过检查的在途读取不追溯取消。

`GET /auth/me` 返回按当前账号过滤的 `navigation` 以及 `permissions`、`roles`、`policyVersion`、`superAdmin`。前端在导航、窗口重新激活、可见页面每 30 秒，以及本浏览器授权保存通知后更新菜单和按钮。403 后刷新权限。UI 更新间隔不影响后端即时拒绝请求。写操作失败后不自动重放。

菜单变更、操作日志、`menu_states.revision` 与策略版本在同一事务提交。修改角色授权会推进策略版本，保留菜单树版本。

## 验证

- `make test-rbac` 使用临时 MySQL 库验证升级与授权保留、菜单增删改、授权范围、策略撤销、编辑冲突、最后一名超级管理员的并发保护及故障处理。
- `make rbac-smoke` 在运行中的 API 上验证筛选、CSRF、身份校验、授权和撤权。运行环境与数据写入范围见[验证清单](development-guide.md#验证要求)。
