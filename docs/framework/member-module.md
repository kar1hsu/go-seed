# C 端会员业务样板

**简体中文** · [English](member-module.en.md)

Member 是独立业务领域。后台账号用于管理，会员账号用于 C 端，两者即使用户名或数字 ID 相同也不代表同一个主体。当前采用账号密码，提供可运行的业务闭环及可参考的目录，不依赖短信或邮件服务。

## 已实现的业务

| 入口 | 行为 |
| --- | --- |
| `POST /api/v1/auth/register` | 创建会员，返回 201。账号唯一，注册与审计原子提交 |
| `POST /api/v1/auth/login` | 返回短期 JWT，设置会员 HttpOnly refresh Cookie |
| `POST /api/v1/auth/refresh` | 轮换 refresh token，重用旧 token 撤销整个会话 |
| `POST /api/v1/auth/logout` | 撤销当前会话并清除 Cookie |
| `GET /api/v1/me` | 查询当前会员公开资料 |
| `PATCH /api/v1/me` | 更新当前会员昵称，校验 revision |
| `POST /api/v1/me/password` | 校验原密码、更新密码、撤销全部会话 |
| `GET /admin-api/v1/member/users` | 按账号、昵称、启停状态分页查询 |
| `GET /admin-api/v1/member/users/:id` | 查看会员详情及最近 20 条变更事件 |
| `PUT /admin-api/v1/member/users/:id/status` | 按 revision 启停。停用后旧会话失效，重新启用需重新登录 |

后台菜单为“业务管理 → 会员管理”。普通角色需要显式授予 `member.user.read`。启停还需要 `member.user.update_status`。

账号为 3–32 位小写 ASCII，以字母开头，允许数字和 `_.-`，创建后不可修改。昵称为 1–64 个 Unicode 字符，拒绝纯空格和控制字符。密码为 12–72 字节，使用 bcrypt cost 12。不能包含 NUL。JSON body 上限 16 KiB。列表 pageSize 上限 100。

公开资料只有 id、username、nickname、revision、createdAt，不包含密码哈希、token version、启停信息或管理员权限。没有公开会员列表。个人资料接口不接受目标用户 ID。后台不能读取或设置会员密码。

## 身份与会话

- 会员 access JWT：EdDSA（Ed25519），默认 15 分钟，`kind=member`、issuer `${APP_NAMESPACE}-member`、audience `${APP_NAMESPACE}-app-api`，由 member-rpc 使用独立 `MEMBER_TOKEN_PRIVATE_KEY` 签发，app-api 只持有 `MEMBER_TOKEN_PUBLIC_KEY` 验签。刷新恢复另用 `MEMBER_REFRESH_KEY`。
- 会员 refresh token：随机值，数据库只保存 SHA-256 摘要。会话默认 7 天绝对有效期，刷新不延长整个会话寿命。
- 会员刷新 Cookie 默认为 `mini_member_refresh`，`PROJECT_NAME=shop` 时为 `shop_mini_member_refresh`。属性为 Host-only、HttpOnly、SameSite=Strict、Path `/api/v1/auth`。生产启用 `MEMBER_COOKIE_SECURE=true` 并使用 HTTPS。
- 所有写请求要求 `X-CSRF: 1`。浏览器来源必须在 `MEMBER_ALLOWED_ORIGINS`。默认不启用跨域 CORS。C 端页面使用同源代理。CLI 仍需 CSRF 请求头。
- JWT 仅作入口校验。member-rpc 从主库确认账号启用、token version、session 未撤销且未过期。退出、改密和停用后，新请求不能沿用旧 JWT。
- refresh token 只能消费一次。并行刷新可能触发重放保护，客户端必须串行刷新。为同一次刷新生成并复用 `X-Refresh-Key`（32 字节随机 base64url，43 字符，无 padding），可在 60 秒内取回尚未消费的同一后继 token。没有重试标识时按严格重用检测处理。标识在结果未知时保留，成功后清除。不能用新标识重试旧 Cookie。

会员不使用管理员的 Cookie、密钥、权限或会话表。会员 JWT 无法用于后台。管理员 JWT 无法作为会员访问 `/me`。

## 数据、权限与事务

```text
C 端 HTTP → app-api → member-rpc → account → repository → MEMBER_MYSQL_DATABASE
后台 HTTP → admin-api → member-rpc → system-rpc.CheckAccess
                                 → management → repository → MEMBER_MYSQL_DATABASE
```

MySQL 实例可以共用，逻辑数据库与账号分开。member 数据库包含 users、member_sessions、member_refresh_tokens、audit_events。没有跨库外键或跨域 Join。会员账号的权限是“当前登录主体自己的资料”。当前没有租户、会员角色或面向 C 端的 Casbin 权限模型。

后台用例固定选择权限键，并通过 system 验证原始管理员 JWT、当前会话、账号状态与当前权限。member-rpc 的授权查询仅允许 `CheckAccess` 的 `member.` 范围，另可通过 `GetMemberRateLimits` 读取两项会员限额。授权检查失败时拒绝业务操作，不缓存最终允许结果。授权先于 member 本地事务，已通过授权的在途操作可能完成，不宣称跨数据库原子撤权。

所有会话变更、改密、资料更新与后台启停先锁同一会员行，防止改密/禁用和刷新相互覆盖。个人资料与后台操作带 revision，过期提交返回 409。最近登录时间独立更新，不引发资料编辑冲突。

注册、资料变更、改密和启停的事件与业务写入在本地同一事务提交，审计写入失败会回滚业务。事件记录动作、actor kind/ID、目标会员、时间和 Trace ID，不记录密码、token、昵称正文。事件目前只在会员详情查询，尚未异步汇总到 system 操作日志。

## 本地调用

示例需要 Bash、curl 和 jq，会在开发库中注册一个会员。默认指向本版 Compose 网关。在 `make dev` 模式下，先设置 `member_url=http://127.0.0.1:8180`。Vite 仅代理管理 API。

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

示例退出时清理本机临时 Cookie，注销会话后账号仍然存在。需要自动清理测试账号时使用 `make member-smoke`。

个人资料响应示例（用户名和 ID 使用示例值）

```json
{"code":0,"message":"ok","data":{"id":"1","username":"demo_member","nickname":"示例会员","revision":"2026-10-30T06:00:00.123456Z","createdAt":"2026-10-30T06:00:00Z"},"traceId":"736dc7b9d89893a1e9ad965b6d7e65e4"}
```

修改昵称时将最新 revision 与 nickname 一起发送到 `PATCH /api/v1/me`。收到 409 后重新读取资料再编辑，不自动覆盖。

生成的 [app OpenAPI](../openapi/app.openapi.json) 与 [TypeScript 类型](../../web/admin/src/api/generated/app-schema.ts) 覆盖全部 C 端契约。[独立 client 示例](../../web/admin/src/api/member-client.ts) 不引用管理员 store。显式登录和刷新后由 C 端调用方将 access token 保存在内存，refresh token 由 Cookie 管理。

## 验证与边界

`make test-member` 使用独立临时数据库验证重复注册、双实例刷新重放、并发资料更新、启停/改密撤销、权限失败关闭、审计失败回滚。`make member-smoke` 验证真实 HTTP → RPC 链路、身份隔离、Cookie、DTO、权限拒绝和两个数据库账号的隔离。唯一命名的测试数据结束后清理。

当前未提供短信/邮件、找回密码、第三方登录、头像上传、销户、会员管理端代改密码或 C 端页面。账号和会话的保留/清理策略需按实际项目定义。当前不自动删除过期会话记录。新增模块的复制顺序见[开发教程](new-module-guide.md)。

[系统配置](system-settings.md#默认配置)中的登录限额（默认 120）和注册限额（默认 10）均按可信 IP 每分钟计算。每次注册、登录通过 system-rpc 读取，修改后立即生效，不重置计数。登录再限制 IP + 账号每分钟 10 次，改密按已认证账号每分钟 5 次。每个服务最多并发 4 个密码操作，超限 429 不排长队。
