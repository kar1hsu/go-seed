# 生产配置

**简体中文** · [English](production.en.md)

本页按原版的实际进程列出部署项。开发 Compose 默认使用 `goseed`，默认网关 `8088`。进入发布流程前先确定数据库与私有存储备份、可回退的镜像、证书和密钥分发方式。版本隔离及迁移顺序见[部署指南](deployment.md)。

## 入口与 RPC

生产进程设置 `ENV_MODE=pro`。本地 `.env` 和 Compose 默认为 `dev`。pro 使用 go-zero 生产降载配置，system-rpc 不注册 reflection。公开健康接口仍仅暴露存活/就绪状态。业务 RPC 继续逐方法验证服务凭证和用户身份。

两个 API 在 pro 启动时强制要求对应 `ADMIN_COOKIE_SECURE=true` / `MEMBER_COOKIE_SECURE=true`，允许来源必须是完整 HTTPS Origin。HTTP 由外层可信 HTTPS 网关终止 TLS。网关到 API 应置于受控网络。禁止把任意私网网段整体当作可信代理。`TRUSTED_PROXY_CIDRS` 只填写真实直接代理的 IP/CIDR。解析从右向左越过已信任跳点，遇到首个不信任地址即停止。

RPC 证书由以下变量指定。

| 变量 | 用途 |
| --- | --- |
| `RPC_TLS_CA` | API、member-rpc 及 probe 信任的 PEM CA 文件路径 |
| `SYSTEM_RPC_TLS_NAME` / `MEMBER_RPC_TLS_NAME` | 证书 SAN 中对应服务的主机名 |
| `SYSTEM_RPC_TLS_CERT` / `SYSTEM_RPC_TLS_KEY` | system-rpc 服务端 PEM 证书链和私钥路径 |
| `MEMBER_RPC_TLS_CERT` / `MEMBER_RPC_TLS_KEY` | member-rpc 服务端 PEM 证书链和私钥路径 |

TLS 最低 1.2，客户端验证 CA 与主机名，不提供跳过验证选项。pro 禁止明文 RPC。TLS 保护传输，服务凭证白名单仍负责调用方授权。证书由部署系统签发/轮换并只读挂载。参考 Compose 透传配置，但不捆绑证书、HTTPS 域名或生产密钥。使用独立 Compose override 或编排平台挂载证书到上表路径，API 只挂 CA，RPC 挂各自证书和私钥。pro 的 probe 也使用相同 CA 和对应服务名。

示例配置（路径为容器内路径，证书由部署系统提供）：

```dotenv
ENV_MODE=pro
ADMIN_COOKIE_SECURE=true
MEMBER_COOKIE_SECURE=true
ADMIN_ALLOWED_ORIGINS=https://admin.example.com
MEMBER_ALLOWED_ORIGINS=https://app.example.com
RPC_TLS_CA=/run/secrets/rpc-ca.pem
SYSTEM_RPC_TLS_NAME=system-rpc
MEMBER_RPC_TLS_NAME=member-rpc
SYSTEM_RPC_TLS_CERT=/run/secrets/system.crt
SYSTEM_RPC_TLS_KEY=/run/secrets/system.key
MEMBER_RPC_TLS_CERT=/run/secrets/member.crt
MEMBER_RPC_TLS_KEY=/run/secrets/member.key
```

Compose 的 gateway 使用独立 ingress 网络。`INGRESS_PREFIX` 指定私有 IPv4 的前三段，本版默认 `172.30.86`。子网为 `.0/28`，动态地址池为 `.8/29`，网关固定使用 `.2`。API 只信任该地址的 `/32`。遇到网段冲突时选择未占用的前缀，并在维护窗口重建项目网络。gateway 不与数据库共享网络。开发环境的 API 端口只绑定回环地址。

`admin-web` 仅加入独立的内部网络，只读挂载前端版本目录，不开放宿主机端口。参见[前端发布与回滚](deployment.md#仅发布后台页面)和[生产发版流程](deployment.md#生产发版流程)。

Nginx 参考配置包含 CSP、nosniff、Referrer-Policy 和禁止被嵌入的响应头。Element Plus 运行时样式需要 `style-src 'unsafe-inline'`。脚本仍限定同源。仅在真实 HTTPS 入口添加 `Strict-Transport-Security`，例如 `max-age=31536000`。本地 HTTP 示例不发送 HSTS。多级代理应在边缘覆盖不可信的转发头，并明确每一跳的信任关系。

生产环境必须替换本地的 `admin / admin123`、`root / root` 并设置独立 `APP_NAMESPACE`。先配置 `ADMIN_BOOTSTRAP_PASSWORD`、`MYSQL_ROOT_PASSWORD` 和 [`REDIS_PASSWORD`](deployment.md#redis-密码)。首次 `make init` 为两个 MySQL 业务账号、RabbitMQ、认证与 RPC 生成随机凭证。保留已有 `.env`，不会自动更换正在使用的数据库密码。worker 不需要管理员 JWT 密钥。生产使用独立密码/服务密钥、数据库最小权限、受控 Redis 与私有对象存储。

## 数据与迁移

部署任务使用本版新镜像依次执行 [system](../../services/system/migrations/) 和 [member](../../services/member/migrations/) 的待应用迁移。字典引用依赖 system `00012`，会员限额和操作日志保留天数由 `00013` 初始化，`00019` 将其纳入普通配置权限。定时任务和恢复机制还依赖 `00010` 与 `00011`。菜单表与授权关系升级依赖 `00014` 至 `00017`，按[已有环境升级](deployment.md#已有环境升级)暂停旧版写入并验证数据。普通角色单独授权。迁移进程使用独立连接，取消 2 秒读超时，由 10 分钟命令上下文限定 DDL。不自动回滚/截断审计历史。SQL 的 Down 仅用于可容纳原有列宽的数据，生产回滚前须检查 64 字符以上的审计名称。

[系统配置](system-settings.md#默认配置)中的 `audit_retention_days` 默认为 0，保留所有历史。设置非零值前先制定归档策略。系统不会替运维选择保留期。迁移、部署、备份和证书管理仍由发布流程负责。

## 服务时区

所有容器和 Go 进程统一读取 `TZ`（默认 `Asia/Shanghai`），使用 IANA 名称并随环境配置发布。Go 服务、worker、scheduler、probe 和领域命令均在启动时校验，空值和无效时区直接报错。不运行中修改 `time.Local`。Distroless 服务镜像包含 tzdata，Go 二进制也内嵌 IANA 数据，避免精简系统缺少时区。Compose 同时向 Nginx、MySQL、Redis 和 RabbitMQ 传递该值。固定版本的 MySQL/Redis 镜像自带所需时区数据。

业务按日分组（文件目录、导出文件名）使用配置的日历时区。MySQL 系统时区跟随容器，应用及迁移连接显式设置 `time_zone=+00:00`，保持数据库的 NOW()、时间默认值、驱动读写和 UTC 接口契约一致。Cron 依据统一时区计算，计划时刻以 UTC 保存。切换时区后停用再启用受影响的计划，重新计算下次时间。变更 TZ 后统一重建容器/重启进程。已有文件对象键和存储时间不重写。

## 身份密钥

所有值采用不带 padding 的 base64url。Ed25519 公钥为 32 字节、私钥为 64 字节（Go 的 seed + public 格式），刷新恢复 HMAC 密钥为独立的 32 字节。启动时拒绝错误长度、编码、不配对的私钥/公钥，以及拿公钥或私钥 seed 充当刷新密钥的配置。

| 进程 | JWT 配置 | 刷新恢复配置 |
| --- | --- | --- |
| system-rpc | `ADMIN_TOKEN_PRIVATE_KEY`、`ADMIN_TOKEN_PUBLIC_KEY` | `ADMIN_REFRESH_KEY` |
| admin-api | `ADMIN_TOKEN_PUBLIC_KEY` | 无 |
| member-rpc | `MEMBER_TOKEN_PRIVATE_KEY`、`MEMBER_TOKEN_PUBLIC_KEY` | `MEMBER_REFRESH_KEY` |
| app-api | `MEMBER_TOKEN_PUBLIC_KEY` | 无 |
| worker、scheduler、领域管理命令、管理端 Vite、Nginx | 无 | 无 |

`make init` 生成缺失的两套密钥，校验并保留已有值。不能只保留公钥再静默替换私钥。初始化还会拒绝跨域共用 JWT 密钥、共用刷新密钥，以及把任一身份域的公钥或私钥 seed 填入刷新密钥的情况。生产自行注入时也应保持这些值独立。初始化程序使用标准库 `crypto/ed25519`，本机无 Go 时使用固定 Go 构建容器，敏感值只经 stdin/stdout 捕获，不出现在命令行或初始化日志。`.env` 原子写入且权限为 0600。已有 `.env` 中的 `ADMIN_TOKEN_SECRET` / `MEMBER_TOKEN_SECRET` 仅作为旧配置保留，服务已不再读取，也不会传给本地子进程或 Compose 服务。

本地 `make dev` 按各服务 YAML 的变量引用筛选环境，Vite 仅接收端口等必要配置。Compose 分别注入上表密钥。生产应由部署系统注入并限制配置读取权限，不把完整 `.env` 注入所有容器。

密钥更新采用协调切换：先准备配对密钥，再同步更新签发 RPC 与对应 API 并重启。当前只有单个有效公钥，不提供多 `kid` 过渡或 HS256 降级兼容。只轮换 JWT 密钥时保留 `*_REFRESH_KEY`。有效刷新 Cookie 可换取新 access token。刷新密钥另行轮换会影响正在恢复的刷新请求，应避开恢复窗口或接受这些会话重新登录。

## Go 运行镜像

六个 Go 服务使用 `gcr.io/distroless/static-debian13:nonroot`，Dockerfile 固定多架构 manifest digest，保留 UID/GID 65532。构建阶段继续使用固定 Go 版本并 `CGO_ENABLED=0`。每个镜像只带本进程的配置、服务二进制、probe 和预设权限的数据目录。只有 system-rpc 和 member-rpc 镜像额外携带各自的管理命令。运行环境没有 shell、包管理器或编译工具。网关与基础设施分别使用 [Compose 文件](../../deploy/compose/compose.yaml) 声明的镜像。

CA 证书与 tzdata 由 static 镜像提供，`TZ` 及 Go 内嵌时区数据继续生效。健康检查通过 exec 形式调用 `/app/probe`，`make compose-migrate`、`make compose-bootstrap` 直接执行领域二进制，不依赖 shell。上传目录 `/app/data/files` 预设为 65532 所有，命名卷沿用该权限。生产 bind mount 也需授予该 UID 写权限。

`make test-runtime` 逐一构建六个 Go 镜像，在隔离网络、只读根文件系统和临时文件卷中检查 UID/GID、CA、文件读写、配置隔离和可执行文件。system-rpc 额外覆盖三个时区。该检查已接入 CI。完整业务联调仍使用 Compose 和各 smoke 命令。

诊断使用容器日志、probe 或单独的调试容器。运行镜像不支持 `docker exec ... sh/date/ls`。更新基础镜像时显式更新 digest，并重跑容器健康、迁移、认证、时区和文件写入检查。官方资料：[运行镜像内容](https://github.com/GoogleContainerTools/distroless/blob/main/base/README.md)、[维护中的镜像](https://github.com/GoogleContainerTools/distroless#what-images-are-available)。

## 可观测性部署

`GRAFANA_ENABLED=false` 时只需为日志预留宿主机磁盘。`make init` 在项目根创建 `logs/`，按服务设置可写子目录。Go 镜像继续以 UID 65532 运行，Compose 通过 `LOG_GID` 追加宿主机组权限。在 Linux 上迁移目录或更换运行用户时，确保该组仍有读写权限，避免将目录开放给所有人。

启用内置观测时，Alloy 只读挂载这棵目录，采集位置写入独立数据卷。线上应限制日志目录读权限，监控磁盘余量，并按保留要求归档已退出副本的目录。Grafana 查询权限、OTLP 传输和尾部采样见[可观测性生产配置](observability.md#生产配置)。

## 消息与调度

worker 用独立凭证连接 RabbitMQ，生产部署启用 `RABBITMQ_TLS=true` 并配置可信证书与对应端口。随仓库提供的 Compose 固定连接开发网络内的明文 RabbitMQ。各环境隔离虚拟主机、用户与队列名。监控最旧待投递 outbox、发布确认后超过 10 分钟仍未领取的任务、过期执行租约、未确认消息、死信积压、调度失败和最终失败任务。发布与消费连接各自重连，任一连接不可用都会影响就绪探针。调度器使用 MySQL 与 Redis，所有副本需使用相同环境、时区和数据库。多主机文件操作需共享存储。

应用副本数与基础设施可用性分别规划。生产部署需要独立安排 RabbitMQ 集群、Redis 故障转移与数据库备份。迁移和扩容见[文件与任务](files-and-tasks.md#升级与多副本部署)。
