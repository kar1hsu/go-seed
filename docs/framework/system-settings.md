# 字典管理与系统配置

管理员在 `/system/dictionaries` 维护可选项，在 `/system/settings` 保存参数。固定选项优先使用字典单选，其他值按语义选文本、整数、布尔或 JSON。变更历史可在[操作日志](operation-audit.md)查询。

## 字典

左侧列出字典和各自的项数，右侧显示所选字典的选项值、标签、排序和启停状态。默认选中第一个字典。有编辑权限的管理员可通过「编辑字典」增减字典项。

字典标识和配置键使用同一规则，长度为 1–64 位，以小写英文字母开头，只可包含小写英文字母、数字和下划线。例如 `order_status` 和 `dev_0001`。该限制不适用于字典项值或配置值。

每个字典包含不可变的 `code`、名称、说明、启停状态以及最多 200 个字典项。字典项的 `value` 在同一字典中唯一且区分大小写，`label` 为显示文字，`sort` 为 0–9999 的整数，读取时按 sort、value 排序。名称、值和标签最多 64 字，说明最多 256 字。

字典与所有字典项在一次本地事务中保存。更新请求提交完整的 items 数组，空数组表示清空。服务端校验字典的 revision，再整体替换字典项。另一编辑者先保存后，旧 revision 请求返回 409，不能静默覆盖。修改字典值相当于移除旧选项并新增选项。

字典与字典项的启停状态分别保存，管理接口可查看停用记录。字典停用后才允许删除，删除同时移除字典项并保留历史审计。系统配置引用的字典和字典项必须保持启用。允许修改字典名称、选项标签和排序，配置列表下次查询时展示最新名称和标签。

## 系统配置

配置键 `code` 与值类型创建后不可修改。键名示例包括 `site_title` 和 `order_page_size`。配置值由 RPC 按下表校验。

| 类型 | 存储和输入约定 |
| --- | --- |
| text | UTF-8 文本，允许空字符串及换行 |
| integer | 规范十进制的有符号 int64 字符串，不经 JavaScript Number 转换 |
| boolean | 字符串 `true` 或 `false` |
| json | 合法 JSON，移除无意义空白，保留大整数原始数值精度 |
| dictionary | 从启用的字典中单选，保存字典标识 `dictionaryCode` 与字典项原值 `value` |

所有配置值上限为 4096 字节。配置支持关键词、启停筛选与分页。编辑、删除携带 revision，删除前必须停用。配置读写不修改 Casbin 策略版本。

列表中的 JSON 配置通过「查看 JSON」打开只读弹窗，按层级缩进显示，保留原始数值精度。

有读取权限的管理员能看到配置值，审计历史也会记录变更。数据库密码、JWT 签名私钥和服务凭证应由部署环境或密钥管理系统提供。普通自定义参数需要业务代码显式读取，不会自动覆盖进程配置。app-api 不提供通用配置查询。

## 内置配置

打开「系统管理 → 系统配置」，选择带有「内置」标记的行。保存只修改数值，配置键、类型、名称和说明固定，不能停用或删除。列表响应的 `rule` 给出整数上下限和额外编辑权限。修改需同时持有 `system.setting.read`、`system.setting.update` 和对应的以下权限。

| 配置键 | 初始值 | 范围 | 额外权限 |
| --- | --- | --- | --- |
| `member_register_per_minute` | 10 次 / IP / 分钟 | 1–10000 | `system.setting.member_rate` |
| `member_login_per_minute` | 120 次 / IP / 分钟 | 1–10000 | `system.setting.member_rate` |
| `audit_retention_days` | 0 天，永久保留 | 0–3650 | `system.setting.audit_retention` |

- **会员限额**。保存成功后，下一次有效注册或登录请求通过受限的 `GetMemberRateLimits` RPC 读取 system 主库的已提交值。所有实例使用同一份配置和原 Redis 计数窗口，调整限额不会清零。配额读不到或非法时拒绝该次请求。仅限制 C 端，其他限流规则见[会员样板](member-module.md)。
- **操作日志**。缩短保留期需要在后台二次确认。保存不会立即删除数据，下一次实际执行的[系统清理](files-and-tasks.md)按最新值处理。每次最多删除 1000 条过期记录。读取、锁定配置行和清理在同一事务完成，缺失或非法时保留历史并报告任务失败。仅影响 system 数据库操作日志，不改变宿主机日志、Loki 或会员事件。
- **生效与回退**。无需重启服务。审计写入与设置修改同事务提交，失败时原值继续生效。修改冲突时刷新列表后重新编辑。需要回退时保存原值，已删除的记录需从备份恢复。

## 用字典限定可选值

例如在「字典管理」创建 `order_status`，添加 `pending`「待处理」和 `done`「已完成」。再到「系统配置 → 新增配置」，将值类型设为「字典」，选择「订单状态」和「待处理」。切换字典时需要重新选择配置值。创建请求如下。

```json
{
  "code": "order_default_status",
  "name": "订单默认状态",
  "type": "dictionary",
  "dictionaryCode": "order_status",
  "value": "pending",
  "enabled": true,
  "description": ""
}
```

- 创建、编辑字典型配置需要相应配置写权限和 `system.dictionary.read`。编辑时带上配置的 `revision`，可改选字典或字典项。其他类型不传 `dictionaryCode`。
- 配置列表返回 `dictionaryCode` 和原值。具有字典读取权限时还会返回 `dictionaryName` 和 `valueLabel`，例如「订单状态」和「待处理」。缺少该权限时，后台只读展示编码与值。
- 保存时服务端在事务中核对字典与字典项。字典或字典项不存在、已停用、值不匹配时返回 400，不能通过手填任意字符串绕过校验。
- 停用被引用的字典、移除或停用被引用的字典项会返回 409。停用配置后仍保留引用，便于再次启用。要移除旧选项，先修改相关配置改选其他项，或停用并删除该配置。

## 接口与权限

所有 HTTP 接口以前缀 `/admin-api/v1/system` 开头，API 仅通过 system RPC 调用领域用例。

| 方法 / 路径 | 权限 | 行为 |
| --- | --- | --- |
| GET /dictionaries | system.dictionary.read | 分页查询字典及各自的项数 |
| GET /dictionaries/:id | system.dictionary.read | 字典详情及字典项 |
| POST /dictionaries | system.dictionary.create | 创建字典与字典项，201 |
| PUT /dictionaries/:id | system.dictionary.update | 更新名称、状态及完整字典项集合 |
| DELETE /dictionaries/:id?revision=... | system.dictionary.delete | 删除已停用字典及其字典项 |
| GET /settings | system.setting.read | 分页查询配置 |
| POST /settings | system.setting.create | 创建配置，201 |
| PUT /settings/:id | system.setting.update | 校验原有类型后更新。内置项只改值，另验专项权限 |
| DELETE /settings/:id?revision=... | system.setting.delete | 删除已停用配置 |

写权限依赖相应的读取权限。RPC 方法在 admin-api 服务身份白名单中。用例校验原始 token 的有效会话与最新权限，不能通过用户 ID、角色请求头伪造身份。写事务与授权变更共享策略行锁，避免撤权和写入之间的竞态，但不会无故增加策略版本。

每次成功写入同时保存操作人、对象、修改前后字段及 Trace ID。审计写入失败时，字典、字典项和系统配置的变更一起回滚。查看审计需要独立的 `system.audit.read` 权限，包含配置历史值。

新增字典请求示例：

```json
{
  "code": "order_status",
  "name": "订单状态",
  "description": "订单流程选项",
  "enabled": true,
  "items": [
    { "value": "pending", "label": "待处理", "sort": 10, "enabled": true },
    { "value": "done", "label": "已完成", "sort": 20, "enabled": true }
  ]
}
```

完整响应与生成类型见 [OpenAPI 3](../openapi/admin.openapi.json)。列表沿用 page、pageSize、keyword、enabled。详情返回 `data.record` 与 `data.items`。非法参数 400，未认证 401，无权限 403，不存在 404，重复键/过期 revision/删除启用记录 409，数据库或审计失败 503。

## 启用与验证

按[升级指南](deployment.md#已有环境升级)应用 system 迁移。版本 12 增加可空的字典引用，版本 13 事务写入三项内置配置，版本 18 将旧标识中的点替换为下划线并同步字典引用。新安装自动完成，已有部署需要显式升级。

`make test-rbac` 使用临时数据库验证默认值初始化、专项授权、即时读取、保留策略、引用保护、编辑冲突和审计回滚。`make test-member` 验证跨实例共享的 Redis 计数。`make rbac-smoke` 在运行中的服务验证读写权限、来源校验和真实 HTTP 调用。
