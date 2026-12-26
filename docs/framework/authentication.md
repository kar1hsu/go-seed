# 管理员认证

**简体中文** · [English](authentication.en.md)

## 初始化

按[快速启动](../../README.md#快速启动)或[本地开发](../../README.md#本地开发)完成迁移与首次初始化。`make init` 为 `.env.mini` 补齐缺失的密钥和初始密码，保留已有配置。已有数据先看[升级与备份](deployment.md#已有环境升级)。

仅在 `ENV_MODE=dev` 首次初始化 `admin` 时允许默认密码 `admin123`。其他环境或账号须设置独立的 `ADMIN_BOOTSTRAP_PASSWORD`。至少 8 个字符，按 Unicode 码点计数，UTF-8 编码后不超过 72 字节。

```bash
python3 scripts/system.py -username operator -name 运维管理员 bootstrap
python3 scripts/system.py -username operator disable
# 容器方式在参数最前添加 --compose
```

这些是拥有数据库配置的本地运维命令。禁用操作增加 token version 并撤销全部会话。重新启用账号也不会恢复旧会话。管理员管理接口同时校验角色权限。最后一个启用的超级管理员不能被禁用。

## 数据与会话

- `administrators` 保存规范化小写账号、bcrypt 密码摘要、启用状态和 token version。用户名为 3–32 位小写字母、数字、点、下划线或连字符，以字母开头。新建管理员与改密使用相同的长度规则，不接受空字符。已有账号仍可用原密码登录并改密。
- `admin_sessions` 保存管理员会话，默认绝对有效期 7 天。access token 默认有效期 15 分钟，issuer 为 `${APP_NAMESPACE}-admin`，audience 为 `${APP_NAMESPACE}-admin-api`。
- `admin_refresh_tokens` 仅保存 refresh token 的 SHA-256 摘要、所属会话、使用时间，以及重试标识和后继令牌的摘要。原始值不入库。
- 刷新在数据库事务中串行轮换。刷新可携带 `X-Refresh-Key`（32 字节随机数的无 padding base64url，43 字符）：相同标识在 60 秒内重试，且后继 token 尚未消费时，返回同一后继 refresh token。其他已消费 token 重用仍提交会话撤销并返回 401。伪造的随机值不会撤销其他有效会话。
- 退出撤销当前会话。改密和禁用撤销全部会话。新授权检查读取主库，检查账号、版本、session 到期及撤销状态，不缓存允许结果。过期会话和刷新历史保留用于重用检测，文件清理任务不会删除这些记录。
- 两个 RPC 实例共享数据库即可保持上述语义，不依赖进程内锁或 Redis 通知。已经通过校验的在途请求不追溯取消。

## HTTP 与 RPC

API 契约为 [auth.api](../../apps/admin/api/desc/auth/auth.api)，RPC 契约为 [system.proto](../../services/system/rpc/system.proto)。生成的 [OpenAPI](../openapi/admin.openapi.json) 包含 Bearer、Cookie 与 CSRF 头说明。

HTTP 成功响应保持 `{code,message,data,traceId}`。登录与刷新返回 accessToken、expiresAt 和 admin，refresh token 仅通过 `Set-Cookie` 发给浏览器。

管理员刷新 Cookie 默认为 `mini_admin_refresh`，`PROJECT_NAME=shop` 时为 `shop_mini_admin_refresh`。属性为 HttpOnly、SameSite=Strict、host-only、Path=`/admin-api/v1/auth`。所有认证 POST 要求 `X-CSRF: 1`。有 Origin 时须匹配 `ADMIN_ALLOWED_ORIGINS`，跨站请求被拒绝。GET `/me` 和 POST `/password` 使用 Bearer token，不信任客户端的用户 ID 或角色头。

API 和 RPC 都验证管理员 token 的签名、EdDSA（Ed25519）算法、issuer、audience、有效期和主体类型。RPC 对认证方法额外校验 `admin-api` 服务凭证和方法白名单。未知方法默认拒绝。公开 Ping/CheckReady 只提供非敏感健康信息。

登录使用 Redis 分层限流：每个可信客户端 IP 每分钟 60 次、每个 IP + 账号每分钟 10 次。改密按已认证账号每分钟 5 次。认证服务最多并发执行 4 个密码操作，满载直接返回 429。Redis 不可用时失败关闭。默认只信任 HTTP 连接的源地址。仅当直连代理命中 `TRUSTED_PROXY_CIDRS` 时从右向左解析 X-Forwarded-For，不能用客户端自填的 IP 或账号锁死另一来源的配额。Compose 只信任独立 ingress 网络上的 gateway 地址。直接访问 API 不信任转发头。

`ENV_MODE=pro` 时要求 Secure Cookie、HTTPS Origin 和经过 CA/主机名验证的 RPC TLS。参考[生产配置](production.md)。密钥由部署系统注入，不复用开发 `.env.mini`。

`system-rpc` 使用 `ADMIN_TOKEN_PRIVATE_KEY` 签发，`admin-api` 仅持验签公钥。刷新恢复使用独立的 `ADMIN_REFRESH_KEY`。各进程的密钥分配及轮换见[生产配置](production.md#身份密钥)。

## 浏览器行为

刷新重试标识在 sessionStorage 中暂存，网络失败保留、成功或退出清除。它不是访问凭证。access token 只保存在 Pinia 内存，刷新页面通过 HttpOnly Cookie 恢复会话。单页并发请求合并刷新。支持 Web Locks 的浏览器还会跨标签页串行 Cookie 轮换。不支持 Web Locks 的浏览器并发刷新可能触发重用保护并要求重新登录。

退出和改密通过 BroadcastChannel 通知同源标签页。路由切换会检查当前会话。短期 token 的剩余寿命按响应 Date 和单调时钟计算。401 时尝试刷新，读取请求最多重试一次，刷新确认失效才跳转登录并保留原页面。网络错误、503 不清除会话。写请求不会自动重放。密码更新成功后清除本机 Cookie，并要求所有设备重新登录。

## 验证

```bash
make check test build
make test-auth   # 临时 MySQL 库上的认证用例，包含 race 与两个服务实例并发刷新
make auth-smoke  # 运行中的 admin-api HTTP 登录/刷新/退出/改密链路，不执行迁移
```

测试创建随机账号并在结束后删除自身记录，不修改初始管理员。`AUTH_SMOKE_URL` 可以指向同源 gateway，例如 `http://127.0.0.1:8188`。迁移重复执行、bootstrap 不覆盖、旧刷新令牌重用、会话撤销和非管理员 token 拒绝均有检查。
