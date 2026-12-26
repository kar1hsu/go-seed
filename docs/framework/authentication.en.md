# Administrator authentication

[简体中文](authentication.md) · **English**

## Initial setup

Follow the [quick start](../../README.en.md#quick-start) or [local development guide](../../README.en.md#local-development) to run migrations and complete the initial setup. `make init` fills in missing keys and initial passwords in `.env.mini` and preserves existing settings. If the database already contains data, read [upgrades and backups](deployment.en.md#upgrade-an-existing-installation) first.

The default password `admin123` is allowed only when creating `admin` for the first time with `ENV_MODE=dev`. For any other account or environment, set a unique `ADMIN_BOOTSTRAP_PASSWORD`. Passwords must contain at least 8 Unicode code points and occupy at most 72 bytes in UTF-8.

```bash
python3 scripts/system.py -username operator -name 运维管理员 bootstrap
python3 scripts/system.py -username operator disable
# To run in a container, put --compose before all other arguments.
```

These local administration commands require database configuration. The example uses the display name “运维管理员” (Operations administrator). Disabling an account increments its token version and revokes all sessions. Re-enabling the account leaves those sessions revoked. The administrator management API also checks role permissions. The last enabled super administrator cannot be disabled.

## Data and sessions

- `administrators` stores normalized lowercase usernames, bcrypt password hashes, account status, and token versions. Usernames must be 3–32 characters long, start with a letter, and contain only lowercase letters, digits, periods, underscores, or hyphens. Creating an administrator and changing a password use the same password length limits and reject NUL characters. Existing administrators can still sign in with their original password and change it.
- `admin_sessions` stores administrator sessions with a default absolute lifetime of 7 days. Access tokens expire after 15 minutes by default. The issuer is `${APP_NAMESPACE}-admin` and the audience is `${APP_NAMESPACE}-admin-api`.
- `admin_refresh_tokens` stores only the SHA-256 digest of each refresh token, its session, the time it was used, and digests of the retry key and successor token. Raw values are never stored in the database.
- A database transaction serializes refresh token rotation. A refresh request can include `X-Refresh-Key`, a 43-character unpadded base64url encoding of 32 random bytes. A retry with the same key within 60 seconds returns the same successor refresh token if that token is still unused. Any other reuse of a consumed token commits a session revocation and returns 401. A fabricated random token cannot revoke another valid session.
- Signing out revokes the current session. A password change or account deactivation revokes every session. Each new authorization check reads the primary database to verify the account, token version, session expiration, and revocation status. The final decision to allow a request is never cached. Expired sessions and refresh history are retained to detect reuse. File cleanup jobs leave these records intact.
- Two RPC instances can enforce these rules by sharing a database, without relying on in-process locks or Redis notifications. Requests that have already passed validation can finish.

## HTTP and RPC

The API contract is in [auth.api](../../apps/admin/api/desc/auth/auth.api) and the RPC contract is in [system.proto](../../services/system/rpc/system.proto). The generated [OpenAPI specification](../openapi/admin.openapi.json) documents Bearer authentication, cookies, and CSRF headers.

Successful HTTP responses use the envelope `{code,message,data,traceId}`. Sign-in and refresh responses include accessToken, expiresAt, and admin. The browser receives the refresh token only through `Set-Cookie`.

The administrator refresh cookie defaults to `mini_admin_refresh`. With `PROJECT_NAME=shop`, its name is `shop_mini_admin_refresh`. It is a host-only cookie with HttpOnly, SameSite=Strict, and Path=`/admin-api/v1/auth`. All authentication POST requests require `X-CSRF: 1`. If the Origin header is present, it must match `ADMIN_ALLOWED_ORIGINS`. The API rejects cross-site requests. GET `/me` and POST `/password` use a Bearer token and ignore client-supplied user ID and role headers.

Both the API and RPC services verify the administrator token’s signature, EdDSA (Ed25519) algorithm, issuer, audience, validity period, and subject type. For authentication methods, RPC also checks the `admin-api` service credentials and the method allowlist. Unknown methods are denied by default. The public Ping and CheckReady methods expose only non-sensitive health information.

Redis limits sign-in attempts to 60 per trusted client IP per minute and 10 per IP and account pair per minute. Password changes are limited to 5 per authenticated account per minute. The authentication service runs at most 4 password operations at a time and immediately returns 429 at capacity. Requests fail closed if Redis is unavailable. By default, the service trusts only the source address of the HTTP connection. It parses X-Forwarded-For from right to left only when the directly connected proxy matches `TRUSTED_PROXY_CIDRS`. A client cannot exhaust another source’s quota by supplying an IP address or username. In Compose, only the gateway address on the dedicated ingress network is trusted. Direct API requests cannot use forwarded headers to establish the client address.

With `ENV_MODE=pro`, secure cookies, HTTPS origins, and RPC TLS with CA and hostname verification are required. See [production configuration](production.en.md). Have the deployment system inject keys and keep the development `.env.mini` out of production.

`system-rpc` signs tokens with `ADMIN_TOKEN_PRIVATE_KEY`. `admin-api` holds only the public verification key. Refresh recovery uses a separate `ADMIN_REFRESH_KEY`. See [production configuration](production.en.md#identity-keys) for key distribution and rotation by process.

## Browser behavior

The browser temporarily stores the refresh retry key in sessionStorage. It keeps the key after a network failure and clears it on success or sign-out. The key grants no access on its own. Pinia holds the access token only in memory. Reloading the page restores the session through the HttpOnly cookie. Concurrent requests on one page share a single refresh. Browsers with Web Locks also serialize cookie rotation across tabs. Without Web Locks, concurrent refresh attempts can trigger reuse protection and require another sign-in.

Sign-out and password changes notify same-origin tabs through BroadcastChannel. The app checks the current session on route changes. It uses the response Date header and a monotonic clock to calculate the short-lived token’s remaining lifetime. On 401, the app attempts a refresh and retries a read request at most once. It redirects to sign-in only when the refresh confirms that the session is invalid, preserving the original destination. Network errors and 503 responses leave the session intact. Writes are never replayed automatically. A successful password change clears the local cookie and requires a new sign-in on every device.

## Verification

```bash
make check test build
make test-auth   # Run authentication tests on a temporary MySQL database with race detection and concurrent refreshes from two service instances.
make auth-smoke  # Exercise sign-in, refresh, sign-out, and password changes over HTTP against a running admin-api without running migrations.
```

The tests create randomly named accounts and remove their own records afterward. They leave the initial administrator unchanged. `AUTH_SMOKE_URL` can point to a same-origin gateway such as `http://127.0.0.1:8188`. The checks cover repeated migrations, preservation of existing credentials during bootstrap, reuse of old refresh tokens, session revocation, and rejection of non-administrator tokens.
