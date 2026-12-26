# Audit log

[简体中文](operation-audit.md) · **English**

The audit log at `/system/audit-logs` records committed administrative actions in the system domain. Filter by an actor or target keyword, action type, date, or trace ID. You can page through results or click an actor to narrow the list. The detail view shows the actor’s identity and the target at the time of the action, along with the values before and after the change. The historical name and permissions remain available after a role is deleted.

## Setup and permissions

Follow the [upgrade guide](deployment.en.md#upgrade-an-existing-installation) to run the system migrations, then grant `system.audit.read` in Role management. Migrations do not backfill historical entries.

Super administrators automatically gain access to the new menu. For ordinary roles, explicitly grant Audit log → View audit log (操作日志 → 查看操作日志). This permission exposes the entire system domain’s history, even outside the administrator’s usual scope for managing accounts and roles. Reserve it for people responsible for auditing. Managing users or roles alone does not grant access to the log. For both list and detail requests, RPC verifies the current session and permission and rejects new requests immediately after revocation.

## Actions recorded

| Action | Recorded data |
| --- | --- |
| Create, edit, enable, or disable an administrator | Username, display name, and status |
| Assign administrator roles | Role IDs, codes, and names at the time of assignment |
| Create, edit, enable, disable, or delete a role | Code, name, description, and status. A deletion also retains the permissions |
| Set role permissions | Permission keys before and after the change |
| Change your own password | The password change and revocation of all sessions. Passwords and hashes are excluded |
| Disable an account with a domain command | Source `command`, actor `system-cli`, and the account status change |
| Add, edit, or delete a menu node | Before and after snapshots of the directory, page, or button |
| Change [dictionaries and settings](system-settings.en.md) | Dictionaries, items, setting values, and linked dictionary codes. Never enter credentials |
| Complete a file upload or request deletion | Name, size, and status. File contents, object keys, and storage credentials are excluded |
| Submit a dictionary export or manually retry a task | Task type, status, and generation |
| Manage a schedule or run it manually | Creation, edits, enabling, disabling, deletion, and manual runs. See the task center for automatic runs |

For API requests, the actor comes from the session verified by RPC. Client-supplied identity headers have no effect. Administration commands use actor ID `0` and never impersonate an administrator. The trace ID is empty when there is no request context. Names reflect the time of the action and remain unchanged after a rename.

The [audit event definitions](../../services/system/internal/audit/event.go) list the action types. The member domain stores its own events, which appear in [member details](member-module.en.md#data-permissions-and-transactions). Failed validation, access denials, conflicts, and rolled-back transactions never produce a successful audit entry. Business audits exclude sign-in, refresh, sign-out, failed attempts, and initialization. Service logs still record requests. Saving an unchanged menu or administrator, assigning the same roles, or saving an unchanged role or permission set creates no audit entry and leaves the revision and policy version unchanged. Sign-in failures and refresh token reuse produce redacted security events in a separate log.

## Transactions and data boundaries

The business write and audit entry commit in the same system database transaction. Any required policy version update occurs in that transaction too. If inserting the audit entry fails, the entire change rolls back and the service returns 503. Write the audit entry before returning success. Never defer this write to a background task. A failed password change leaves both the password and sessions unchanged. Audit persistence is independent of the queue. For asynchronous tasks, use the task ID and original trace ID to locate later processing in the [service logs](observability.en.md).

Audit snapshots include only allowlisted fields. The service never serializes complete HTTP or RPC requests or entire GORM entities into the audit log. It excludes passwords, password hashes, cookies, session IDs, and tokens. Lists return summaries only. The detail endpoint reads the changed fields separately. The `audit_logs` table has indexes for time and ID, actor, action type, and trace ID. Historical references have no cascading foreign keys, so deleting a role leaves the log intact.

The application only appends and reads audit entries. It exposes no endpoint to edit, delete, clear, or export them. Operators with database privileges can still modify the records, so the log provides no guarantee of tamper resistance. [Audit retention](system-settings.en.md#default-settings) defaults to 0, which keeps the entire history. Once operators define archival and retention policies, they can set retention to 1–3650 days. The system cleanup job deletes up to 1000 expired records per run. Cross-domain aggregation is not yet available.

## HTTP and RPC

| HTTP | RPC | Permission |
| --- | --- | --- |
| `GET /admin-api/v1/system/audit-logs` | `ListAuditLogs` | `system.audit.read` |
| `GET /admin-api/v1/system/audit-logs/{id}` | `GetAuditLog` | `system.audit.read` |

For list requests, `page` defaults to 1 and the offset must be below 10000. Narrow the filters if there are more than 10000 matches. `pageSize` defaults to 20 and accepts 1–100. `keyword` accepts up to 64 characters and matches literal substrings in the actor and target fields. `action` must be a key from the returned `actions`. `actorId` is a decimal string, with `0` reserved for administration commands. `traceId` must be the full 32-character lowercase hexadecimal identifier.

`from` and `to` are RFC 3339 timestamps with time zones. The start is inclusive and the end is exclusive. If omitted, `to` defaults to the current time and `from` defaults to 90 days before the end. The maximum range is 366 days. COUNT uses the same indexed time range. The frontend converts the selected end date to midnight on the following day in the browser’s local time zone, including the entire selected day. Results are ordered by `created_at DESC, id DESC`. Pagination is live, so new entries may shift records between pages. Detail IDs stay as strings to avoid JavaScript floating-point conversion.

Responses use the standard envelope with `code`, `message`, `data`, and `traceId`. List `data` contains `items`, `actions`, `total`, `page`, and `pageSize`. Detail responses include `record` and `changes`, with each change represented as `{field,label,before:[],after:[]}`. A missing record returns 404, insufficient permissions return 403, invalid filters return 400, and dependency failures return 503. See [OpenAPI](../openapi/admin.openapi.json) for the complete types.

```bash
# TOKEN represents the current administrator’s access token. Never include its value in scripts or logs.
curl -H "Authorization: Bearer $TOKEN" \
  'http://127.0.0.1:8081/admin-api/v1/system/audit-logs?page=1&pageSize=20&action=system.role.grant'
```

## Verification commands

`make test-rbac` uses an isolated temporary MySQL database with race detection to test log fields, historical snapshots, query boundaries, permission revocation, rollback on write failure, and password redaction. `make rbac-smoke` checks permissions, pagination, error codes, and trace ID correlation across the live API → RPC path. `make test-auth` covers password changes and account deactivation affected by audit transactions. `pnpm --dir web/admin test` verifies that delayed responses cannot restore stale data when the detail view changes or closes or after a permission is revoked. Tests clean up only the temporary databases or randomly named records they created.

[Files and tasks](files-and-tasks.en.md) explains the difference between accepting a request and completing the work. Automatic cleanup never appears as an administrator action.
