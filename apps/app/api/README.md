# app-api

面向 C 端应用，提供会员注册、登录、刷新、退出、个人资料与改密。业务操作通过 member RPC 完成，system RPC 用于探测。此进程不直接访问业务表。

[契约入口](desc/app.api) · [路由声明](resources/endpoints.yaml) · [OpenAPI 3](../../../docs/openapi/app.openapi.json)

## 会员接口

注册、登录、刷新和退出使用 `/api/v1/auth/` 前缀。个人资料和改密使用 `/api/v1/me`。写入请求携带 `X-CSRF: 1`，浏览器来源需匹配 `MEMBER_ALLOWED_ORIGINS`。会员凭据独立于管理员凭据。

[会员接口与示例](../../../docs/framework/member-module.md) · [请求定义](desc/member/auth.api) · [会员 RPC](../../../services/member/README.md#rpc-调用范围) · [TypeScript 客户端](../../../web/admin/src/api/member-client.ts)

## 运行与探测

从仓库根目录按[本地开发](../../../README.md#本地开发)准备 `.env.mini`、迁移和依赖，运行 `make dev`。完整容器模式使用 [8188 网关](http://127.0.0.1:8188/api/v1/system/ping) 和相同的 `/api/v1` 路由前缀。下列命令直连本机 API。

```bash
curl -fsS http://127.0.0.1:8180/healthz
curl -fsS http://127.0.0.1:8180/readyz
curl -fsS http://127.0.0.1:8180/api/v1/system/ping
```

`/healthz` 只检查进程。`/readyz` 依次检查 system 与 member RPC 及其依赖，成功返回 HTTP 200，不可用返回 503。业务 Ping 只探测 system RPC。配置见 [etc/app-api.yaml](etc/app-api.yaml)。默认 HTTP 超时 3 秒，system RPC 2 秒，member RPC 3 秒。

接口错误按[统一映射](../../../docs/framework/development-guide.md#错误处理)返回，用响应中的 `traceId` [关联日志](../../../docs/framework/observability.md#从一次失败请求定位原因)。运行 `go test ./apps/app/api/...` 检查当前入口，真实环境用 `make member-smoke` 验证。
