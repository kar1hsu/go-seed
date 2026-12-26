# Dictionaries and system settings

[简体中文](system-settings.md) · **English**

Administrators maintain available options at `/system/dictionaries` and save parameters at `/system/settings`. For a fixed set of options, use a single selection from a dictionary. For other values, choose text, integer, boolean, or JSON according to the meaning of the setting. See the [audit log](operation-audit.en.md) for the change history.

## Dictionaries

The left pane lists dictionaries and their item counts. The right pane shows the selected dictionary’s values, labels, sort order, and enabled status. The first dictionary is selected by default. Administrators with edit access can add or remove items through Edit dictionary (编辑字典).

Dictionary codes and setting keys follow the same rules. They must be 1–64 characters long, start with a lowercase English letter, and contain only lowercase English letters, digits, and underscores. Examples include `order_status` and `dev_0001`. These restrictions do not apply to dictionary item values or setting values.

Each dictionary has an immutable `code`, a name, a description, an enabled status, and up to 200 items. Each item’s `value` is case-sensitive and unique within its dictionary. The `label` is the display text, and `sort` is an integer from 0 to 9999. Reads order items by sort, then value. Names, values, and labels are limited to 64 characters each. Descriptions may contain up to 256 characters.

The dictionary and all its items are saved in one local transaction. Send the complete items array on update. An empty array clears all items. The server checks the dictionary revision before replacing the entire item set. If another editor saves first, a stale revision returns 409 to prevent a silent overwrite. Changing an item’s value is equivalent to removing the old option and adding a new one.

The dictionary and its items have separate enabled states. The management API includes disabled records. Disable a dictionary before deleting it. Deletion removes its items and preserves the audit history. Dictionaries and items referenced by settings must stay enabled. You can change dictionary names, option labels, and sort order. The next settings list query shows the latest names and labels.

## System settings

A setting’s key `code` and value type are fixed at creation. Example keys include `site_title` and `order_page_size`. The RPC service validates values according to these rules.

| Type | Storage and input rules |
| --- | --- |
| text | UTF-8 text. Empty strings and line breaks are allowed |
| integer | Signed int64 in canonical decimal string form, with no conversion to JavaScript Number |
| boolean | The string `true` or `false` |
| json | Valid JSON. Insignificant whitespace is removed and large integers retain their original precision |
| dictionary | One selection from an enabled dictionary. Store the dictionary code `dictionaryCode` and the item’s raw `value` |

Each setting value is limited to 4096 bytes. The list supports keyword and status filters and pagination. Include the revision when editing or deleting a setting. Disable a setting before deleting it. Reading or writing settings leaves the Casbin policy version unchanged.

For JSON settings, choose View JSON (查看 JSON) in the list to open a read-only dialog. It displays nested values with indentation and preserves the original numeric precision.

Administrators with read permission can see setting values, and the audit history records changes. Supply database passwords, JWT signing keys, and service credentials through the deployment environment or a secret manager. Business code must explicitly read custom parameters. They never override process configuration automatically. The app-api service provides no general-purpose settings query.

## Default settings

The initial migration seeds the following three integer settings. They use the same create, read, update, and delete permissions as other settings. You can edit their names, descriptions, values, and enabled status. Once disabled, a setting can be deleted and its key reused. The settings page checks only the general type and format.

| Setting key | Default | Range accepted at runtime |
| --- | --- | --- |
| `member_register_per_minute` | 10 attempts per IP per minute | 1–10000 |
| `member_login_per_minute` | 120 attempts per IP per minute | 1–10000 |
| `audit_retention_days` | 0, keep indefinitely | 0–3650 days |

If a setting is disabled, deleted, recreated with a different type, or outside the accepted range, only that setting falls back to its default. To restore it, save a valid integer under the original key and enable it. No service restart is required.

- [Member](member-module.en.md) registration and sign-in read the latest limits through `GetMemberRateLimits` on the next request. Changing a limit leaves Redis counters intact. If the database read fails, the request returns a service unavailable error.
- The next [system cleanup](files-and-tasks.en.md) uses the latest retention period to delete up to 1000 audit entries per run. If the setting cannot be read, no records are deleted. Retention applies only to the audit log in the system database. Confirm you have a backup before reducing the period.

## Restricting values with a dictionary

In Dictionary management (字典管理), create `order_status` with the options `pending` (“待处理”, Pending) and `done` (“已完成”, Completed). Open System settings → Add setting (系统配置 → 新增配置), choose Dictionary (字典) as the value type, then select Order status (订单状态) and Pending (待处理). When you switch dictionaries, select the setting value again. This request creates the default order status setting.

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

- Creating or editing a dictionary setting requires both the corresponding setting write permission and `system.dictionary.read`. Include the setting’s `revision` when editing. You can select a different dictionary or item. Omit `dictionaryCode` for other value types.
- The settings list returns `dictionaryCode` and the raw value. With dictionary read permission, it also returns `dictionaryName` and `valueLabel`, such as Order status (订单状态) and Pending (待处理). Without that permission, the admin panel displays only the code and value as read-only fields.
- When saving, the server verifies the dictionary and item within the transaction. A missing or disabled dictionary or item, or a mismatched value, returns 400. Entering an arbitrary string cannot bypass this validation.
- Disabling a referenced dictionary or removing or disabling a referenced item returns 409. A disabled setting keeps its reference so it can be enabled again. To remove an old option, first change any affected settings to another option or disable and delete them.

## Endpoints and permissions

All HTTP endpoints use the prefix `/admin-api/v1/system`. The API calls domain use cases exclusively through system RPC.

| Method and path | Permission | Behavior |
| --- | --- | --- |
| GET /dictionaries | system.dictionary.read | List dictionaries with pagination and item counts |
| GET /dictionaries/:id | system.dictionary.read | Fetch dictionary details and items |
| POST /dictionaries | system.dictionary.create | Create a dictionary and its items. Returns 201 |
| PUT /dictionaries/:id | system.dictionary.update | Update the name, status, and complete set of items |
| DELETE /dictionaries/:id?revision=... | system.dictionary.delete | Delete a disabled dictionary and its items |
| GET /settings | system.setting.read | List settings with pagination |
| POST /settings | system.setting.create | Create a setting. Returns 201 |
| PUT /settings/:id | system.setting.update | Update the value, name, description, and enabled status while preserving the original type |
| DELETE /settings/:id?revision=... | system.setting.delete | Delete a disabled setting |

Write permissions require the corresponding read permissions. The RPC methods are on the allowlist for the admin-api service identity. Each use case validates the original token’s active session and current permissions. User ID or role headers cannot be used to impersonate another user. Write transactions and authorization changes lock the same policy row, preventing races with revocation without unnecessarily incrementing the policy version.

Each successful write also records the actor, target, field values before and after the change, and trace ID. If the audit write fails, changes to dictionaries, items, and settings roll back together. Viewing the audit log, including historical setting values, requires the separate `system.audit.read` permission.

The following request creates an order status dictionary with options for the order workflow.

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

See [OpenAPI 3](../openapi/admin.openapi.json) for complete responses and generated types. Lists use page, pageSize, keyword, and enabled. Details return `data.record` and `data.items`. Invalid parameters return 400, unauthenticated requests return 401, insufficient permissions return 403, and missing records return 404. Duplicate keys, stale revisions, and attempts to delete enabled records return 409. Database or audit failures return 503.

## Setup and verification

Follow the [upgrade guide](deployment.en.md#upgrade-an-existing-installation) to apply the system migrations. Version 12 adds nullable dictionary references, version 13 seeds defaults, version 18 standardizes identifiers with underscores and updates dictionary references, and version 19 removes two legacy permissions specific to these settings. Fresh installations run these steps automatically. Existing deployments require an explicit upgrade.

`make test-rbac` uses a temporary database to verify default initialization, grants for ordinary roles, fallback values after disabling or deleting a setting, immediate reads, retention, reference protection, edit conflicts, and audit rollback. `make test-member` checks Redis counters shared across instances. `make rbac-smoke` tests read and write permissions, origin checks, and actual HTTP calls against running services.
