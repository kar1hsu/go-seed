# 角色授权与菜单

开发者在仓库声明页面和操作。管理员在角色管理中授权，在菜单管理中调整导航。变更记录见[操作日志](operation-audit.md)。

## 初始化与升级

首次部署通过 `make bootstrap` 或 `make compose-bootstrap` 同步权限并初始化超级管理员。已有环境按[升级指南](deployment.md#已有环境升级)同步新声明。

`bootstrap` 不修改已有密码。`policy_states.bootstrapped` 记录首次超级管理员初始化，后续执行不会恢复被移除的角色。没有可用超级管理员时应排查变更，通过受控运维恢复，不能依赖重复 bootstrap 提权。

普通角色仅拥有明确勾选的权限，同步目录不会自动追加授权。内置 `super_admin` 是例外：始终拥有全部有效目录权限。它不可改名、停用、删除或编辑权限。新增超级管理员只允许现有超级管理员分配此角色。不能停用自己，也不能移除或停用最后一个启用的超级管理员，领域禁用命令遵守同样规则。

## 权限与契约

以下是账号、角色与菜单的权限。字典和配置、文件和任务、会员分别见[配置权限](system-settings.md#接口与权限)、[任务与文件](files-and-tasks.md)和[会员样板](member-module.md)。

| 权限键 | 页面/操作 |
| --- | --- |
| `system.user.read` | 管理员菜单、列表 |
| `system.user.create` | 新增管理员 |
| `system.user.update` | 修改姓名、启用/停用 |
| `system.user.assign_role` | 分配角色，同时需要 `system.role.read` |
| `system.menu.read` / `system.menu.update` | 查看菜单树 / 保存菜单布局 |
| `system.role.read` | 角色菜单、角色列表、权限目录 |
| `system.role.create` | 新增角色 |
| `system.role.update` | 修改名称/说明、启用/停用 |
| `system.role.grant` | 设置菜单、按钮权限 |
| `system.role.delete` | 删除未分配给成员的角色 |

按钮权限依赖对应菜单读取权限，前端自动补齐依赖，服务端拒绝缺失依赖的授权请求。普通管理员不能授予自己没有的权限，也不能操作权限超过自己的角色或账户。禁用角色的潜在权限仍参与范围判断。普通管理员不能修改自己的角色关联。页面中的 `manageable`、`assignable` 只辅助交互，保存时服务端重新检查。

权限目录：[permissions.yaml](../../services/system/resources/permissions.yaml)。路由声明：[endpoints.yaml](../../apps/admin/api/resources/endpoints.yaml)。菜单声明：[menu.yaml](../../web/admin/src/router/menu.yaml)。`make gen-web` 和 `make check` 检查重复项、权限引用、组件白名单和 HTTP 路由覆盖。运行中的同步命令只写权限目录，不写菜单、角色授权或成员关系。`make gen-web` 从同一菜单声明生成前端路由目录和 system 的菜单目录。新增页面随代码发布，已有实例会把新页面补入默认分组。

### 菜单管理

| 需要调整的内容 | 修改位置 | 生效方式 |
| --- | --- | --- |
| 页面路径、组件、新页面 | [菜单声明](../../web/admin/src/router/menu.yaml)、[组件注册](../../web/admin/src/router/index.ts)及[生成校验白名单](../../web/admin/scripts/resources.mjs) | `make gen-web`，重新发布管理端和 system 服务 |
| 分组、顺序、标题、图标和显隐 | 后台「菜单管理」，存入 `menu_layouts` | 保存后更新导航，保留页面原有路径与权限键 |
| 可授予的权限 | 各领域的 `resources/permissions.yaml` 和 API 路由映射 | 生成聚合目录，用新版命令同步 `permissions` 表并更新服务 |
| 角色授权和用户归属 | 后台「角色管理」「管理员管理」 | 写入 `role_permissions` 和 `admin_roles`，策略版本随事务更新 |

后台编辑已有页面不需要填写路径。新增路由的组件必须随前端发布。修改权限声明后只生成文件不会更新数据库，修改角色也不会改写仓库文件。

打开「系统管理 → 菜单管理」查看分组与页面。使用上下箭头调整同级顺序，在「编辑」中修改名称、图标、显隐或页面所属分组。移走全部页面后可以移除空分组。「应用到菜单树」只修改当前草稿，点击「保存菜单」后侧栏、面包屑和已打开的页签立即使用新布局。其他标签页收到通知后更新，其他管理员在导航、重新聚焦或下一次会话轮询时更新。

布局保存在 system 数据库。隐藏分组会隐藏整个分组的侧栏入口，拥有权限的管理员仍可通过原地址访问页面。角色的页面与按钮权限仍在「角色管理」配置。只有具有 `system.menu.update` 的管理员可以保存，变更和操作日志在同一事务中写入。多人编辑发生版本冲突时，保留本地草稿，重新加载后可以基于新版本调整。

## 管理接口

HTTP 前缀 `/admin-api/v1/system`，所有管理接口要求管理员 Bearer token。写操作另要求 `X-GoSeed-CSRF: 1` 和同源策略。

| 方法/路径 | 行为 |
| --- | --- |
| GET / PUT `/menus` | 查看 / 原子保存整棵菜单树，数组顺序即展示顺序 |
| GET / POST `/administrators` | 筛选分页 / 新增，创建成功为 201 |
| PATCH `/administrators/{id}` | 姓名与状态 |
| PUT `/administrators/{id}/roles` | 替换关联角色 |
| GET / POST `/roles` | 筛选分页 / 新增，创建成功为 201 |
| PATCH `/roles/{id}` | 名称、说明与状态 |
| PUT `/roles/{id}/permissions` | 替换角色权限 |
| DELETE `/roles/{id}?revision=...` | 删除未使用的角色 |
| GET `/permissions` | 有效权限目录与依赖 |

ID 为十进制字符串。列表默认 `page=1&pageSize=20&enabled=all`，每页最多 100。`enabled` 支持 all/enabled/disabled，关键词最多 64 字。更新、授权、删除必须携带列表记录的 `revision`。冲突返回 409，重新加载后再操作，不自动覆盖其他人的变更。goctl 对 DELETE 的 form 标签输出 formData，生成脚本按 httpx 实际查询参数行为归一化为 OpenAPI query。

账号为 3–32 位小写 ASCII 字符，以字母开头，可含数字、点、下划线和短横线。初始密码为 12–72 字节。新账号默认无角色，创建后显式分配。当前不提供管理员硬删除和替其他人重置密码，用户可以在账户安全页自行改密。

## 一致性与撤销

关系表 `roles / permissions / admin_roles / role_permissions` 是授权事实来源，没有第二套 casbin_rule。授权器每次从主库检查账号、会话、token version 与 `policy_states.version`，再使用匹配版本的不可变 Casbin 快照。关系和版本从同一个可重复读事务快照加载，多实例无需依赖通知才发现更新。主库或策略加载失败返回不可用，不用旧缓存放行。

所有角色和权限写操作先锁定策略状态行，在同一事务更新关系与版本。并发变更因此串行化，也保护最后一个超级管理员。禁用账户撤销全部会话，重新启用不会恢复旧 token。撤销提交后启动的新授权检查立即生效，已通过检查的在途读取不追溯取消。

`GET /auth/me` 返回 permissions、roles、policyVersion、superAdmin。前端在导航、窗口重新激活、可见页面每 30 秒，以及本浏览器授权保存通知后更新菜单和按钮。403 后刷新权限。UI 更新间隔不影响后端即时拒绝请求。写操作失败后不自动重放。

菜单布局的修订号独立于授权策略版本，调整导航不触发角色授权变更。

## 验证

- `make test-rbac` 使用临时 MySQL 库验证授权范围、策略撤销、编辑冲突、最后一名超级管理员的并发保护及故障处理。
- `make rbac-smoke` 在运行中的 API 上验证筛选、CSRF、身份校验、授权和撤权。运行环境与数据写入范围见[验证清单](development-guide.md#验证要求)。
