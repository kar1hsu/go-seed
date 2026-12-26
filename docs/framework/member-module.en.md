# Sample member module for client applications

[简体中文](member-module.md) · **English**

Member is a separate business domain. Administrator accounts are for management, and member accounts are for the client application. A matching username or numeric ID does not make them the same identity. The module uses usernames and passwords and provides a working end-to-end flow and a reference directory structure without requiring SMS or email services.

## Supported operations

| Endpoint | Behavior |
| --- | --- |
| `POST /api/v1/auth/register` | Create a member and return 201. Usernames are unique. Registration and the audit event commit atomically |
| `POST /api/v1/auth/login` | Return a short-lived JWT and set the member’s HttpOnly refresh cookie |
| `POST /api/v1/auth/refresh` | Rotate the refresh token. Reusing an old token revokes the entire session |
| `POST /api/v1/auth/logout` | Revoke the current session and clear the cookie |
| `GET /api/v1/me` | Fetch the current member’s public profile |
| `PATCH /api/v1/me` | Update the current member’s nickname after checking the revision |
| `POST /api/v1/me/password` | Verify the current password, change it, and revoke all sessions |
| `GET /admin-api/v1/member/users` | List members with pagination and filters for username, nickname, and enabled status |
| `GET /admin-api/v1/member/users/:id` | View member details and the 20 most recent change events |
| `PUT /admin-api/v1/member/users/:id/status` | Enable or disable a member after checking the revision. Disabling invalidates existing sessions. Re-enabling requires a new sign-in |

In the admin panel, open Business management → Member management (业务管理 → 会员管理). Ordinary roles must be explicitly granted `member.user.read`. Enabling and disabling accounts also requires `member.user.update_status`.

Usernames must be 3–32 lowercase ASCII characters long and start with a letter. They may include digits and `_.-` and cannot be changed after creation. Nicknames must contain 1–64 Unicode characters. Whitespace-only names and control characters are rejected. Passwords must be 12–72 bytes long and cannot contain NUL. The service hashes them with bcrypt at cost 12. JSON bodies are limited to 16 KiB. The maximum pageSize is 100.

The public profile contains only id, username, nickname, revision, and createdAt. It excludes password hashes, token versions, enabled status, and administrator permissions. There is no public member list. Profile endpoints accept no target user ID. Administrators cannot read or set member passwords.

## Identity and sessions

- Member access JWTs use EdDSA (Ed25519) and expire after 15 minutes by default. They carry `kind=member`, issuer `${APP_NAMESPACE}-member`, and audience `${APP_NAMESPACE}-app-api`. The member-rpc service signs them with a separate `MEMBER_TOKEN_PRIVATE_KEY`. The app-api service holds only `MEMBER_TOKEN_PUBLIC_KEY` for verification. Refresh recovery uses a separate `MEMBER_REFRESH_KEY`.
- Member refresh tokens are random values. The database stores only their SHA-256 digests. Sessions have an absolute lifetime of 7 days by default. Refreshing a token never extends the session lifetime.
- The member refresh cookie defaults to `mini_member_refresh`. With `PROJECT_NAME=shop`, its name is `shop_mini_member_refresh`. It is a host-only cookie with HttpOnly, SameSite=Strict, and Path `/api/v1/auth`. In production, set `MEMBER_COOKIE_SECURE=true` and use HTTPS.
- All writes require `X-CSRF: 1`. Browser origins must appear in `MEMBER_ALLOWED_ORIGINS`. CORS is disabled by default. Serve client pages through a same-origin proxy. CLI requests also require the CSRF header.
- JWT validation is the initial check. The member-rpc service checks the primary database for an enabled account, a matching token version, and an unrevoked, unexpired session. After sign-out, a password change, or account deactivation, new requests cannot reuse the old JWT.
- Each refresh token can be consumed only once. Concurrent refreshes may trigger replay protection, so clients must serialize them. Generate one `X-Refresh-Key` per refresh operation and reuse it for retries. Encode 32 random bytes as 43 base64url characters without padding. A retry within 60 seconds can recover the same successor token if it is still unused. Without a retry key, strict reuse detection applies. Keep the key while the outcome is unknown and clear it after success. Never retry an old cookie with a new key.

Members use separate cookies, keys, permissions, and session tables from administrators. A member JWT cannot access the admin panel. An administrator JWT cannot access `/me` as a member.

## Data, permissions, and transactions

```text
Client HTTP → app-api → member-rpc → account → repository → MEMBER_MYSQL_DATABASE
Admin HTTP → admin-api → member-rpc → system-rpc.CheckAccess
                                    → management → repository → MEMBER_MYSQL_DATABASE
```

The domains can share a MySQL instance but use separate logical databases and database accounts. The member database contains users, member_sessions, member_refresh_tokens, and audit_events. There are no cross-database foreign keys or cross-domain joins. Members can access only their own profile while signed in. The module currently has no tenants, member roles, or client-facing Casbin permission model.

Each administrative use case selects a fixed permission key and asks system to verify the original administrator JWT, current session, account status, and current permissions. For authorization, member-rpc can call `CheckAccess` only for keys under `member.`. It can also read the two member limits through `GetMemberRateLimits`. If authorization fails, the operation is denied. The final decision to allow an operation is never cached. Authorization precedes the local member transaction, so an operation already authorized may finish. Revocation is not atomic across databases.

Session changes, password changes, profile updates, and administrator actions to enable or disable an account all lock the same member row first. This prevents a refresh and a simultaneous password change or account deactivation from overwriting each other’s updates. Profile and administrator updates include a revision. Stale submissions return 409. The last sign-in time is updated independently to avoid profile edit conflicts.

Registration, profile changes, password changes, and account activation or deactivation commit their events in the same local transaction as the business write. If an audit write fails, the business change rolls back. Events record the action, actor type and ID, target member, timestamp, and trace ID. They exclude passwords, tokens, and the nickname itself. Events are available only through member details. They are not yet aggregated asynchronously into the system audit log.

## Local API example

This example requires Bash, curl, and jq and registers a member in the development database. It defaults to this edition’s Compose gateway. When using `make dev`, set `member_url=http://127.0.0.1:8180` first. Vite proxies only the administration API. The prompt asks for a local test password. The example nickname “示例会员” means “Sample member.”

```bash
(
  set -euo pipefail
  umask 077
  member_url="${member_url:-http://127.0.0.1:8188}"
  cookies=$(mktemp)
  trap 'rm -f "$cookies"' EXIT
  username="demo_$(date +%s)_$RANDOM"
  read -r -s -p '输入本地测试密码（12–72 字节） ' password
  printf '\n'
  payload=$(printf '%s' "$password" | jq -Rs --arg username "$username" '{username: $username, password: .}')
  unset password
  printf '%s' "$payload" | jq '. + {nickname: "示例会员"}' |
    curl -fsS -H 'Content-Type: application/json' -H 'X-CSRF: 1' \
      --data-binary @- "$member_url/api/v1/auth/register"
  access=$(printf '%s' "$payload" |
    curl -fsS -c "$cookies" -H 'Content-Type: application/json' -H 'X-CSRF: 1' \
      --data-binary @- "$member_url/api/v1/auth/login" | jq -er '.data.accessToken')
  unset payload
  curl -fsS -H "Authorization: Bearer $access" "$member_url/api/v1/me"
  curl -fsS -b "$cookies" -c "$cookies" -H 'X-CSRF: 1' \
    -X POST "$member_url/api/v1/auth/refresh" | jq '{code, traceId}'
  curl -fsS -b "$cookies" -H 'X-CSRF: 1' -X POST "$member_url/api/v1/auth/logout"
)
```

The example removes the temporary local cookie file on exit. Signing out leaves the account in the database. Use `make member-smoke` if you need the test account removed automatically.

The following profile response uses a sample username and ID.

```json
{"code":0,"message":"ok","data":{"id":"1","username":"demo_member","nickname":"示例会员","revision":"2026-10-30T06:00:00.123456Z","createdAt":"2026-10-30T06:00:00Z"},"traceId":"736dc7b9d89893a1e9ad965b6d7e65e4"}
```

To change a nickname, send the latest revision with the nickname to `PATCH /api/v1/me`. If you receive 409, fetch the profile again before editing. Never overwrite a conflicting update automatically.

The generated [app OpenAPI specification](../openapi/app.openapi.json) and [TypeScript types](../../web/admin/src/api/generated/app-schema.ts) cover all client-facing contracts. The [standalone client example](../../web/admin/src/api/member-client.ts) has no dependency on the administrator store. After an explicit sign-in or refresh, the client application keeps the access token in memory. The cookie holds the refresh token.

## Verification and limitations

`make test-member` uses an isolated temporary database to test duplicate registrations, refresh token replay across two instances, concurrent profile updates, revocation after account status and password changes, denial on authorization failure, and rollback on audit failure. `make member-smoke` verifies the live HTTP → RPC path, identity isolation, cookies, DTOs, permission denials, and separation of the two database accounts. Tests clean up their uniquely named data afterward.

The module currently omits SMS and email, password recovery, third-party sign-in, avatar uploads, account closure, administrator resets of member passwords, and client-facing pages. Define account and session retention and cleanup policies for your project. Expired sessions are not automatically deleted. See the [development tutorial](new-module-guide.en.md) for the order in which to copy components when adding a module.

The sign-in limit (default 120) and registration limit (default 10) in [system settings](system-settings.en.md#default-settings) both apply per trusted IP per minute. Each registration and sign-in reads the limits through system-rpc, so changes take effect immediately without resetting counters. Sign-in also allows up to 10 attempts per IP and account pair per minute. Password changes are limited to 5 per authenticated account per minute. Each service runs up to 4 password operations concurrently. Excess requests receive 429 without joining a long queue.
