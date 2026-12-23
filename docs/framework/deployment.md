# 部署、升级与数据保留

本页用于已经有工作区的开发者。首次安装请按[快速启动](../../README.md#快速启动)执行。本文命令从仓库根目录运行，使用本版的 `.env`。服务定义见 [Compose](../../deploy/compose/compose.yaml)，环境变量模板见 [.env.example](../../.env.example)。

## 并行运行两版

| 项目 | 原版 | Mini 版 |
| --- | --- | --- |
| 发布分支 / 开发分支 | `main` / `0.x` | `mini` / `0.x-mini` |
| Compose 项目 / 配置 | `goseed` / `.env` | `goseed-mini` / `.env.mini` |
| 网关 / Vite | `8088` / `5173` | `8188` / `5273` |
| 管理 API / C 端 API | `8081` / `8080` | `8181` / `8180` |
| 宿主机 system / member RPC | `19001` / `19002` | `19101` / `19102` |
| MySQL / Redis | `13306` / `16379` | `14306` / `17379` |
| 任务依赖 | RabbitMQ `15673`、Redis 调度锁 | Asynq 使用 Redis DB 1 |
| 本机 worker / scheduler | `19201` / `19202` | `19301` / `19302` |
| Grafana / Loki / Tempo / OTLP | `13000` / `13100` / `13200` / `14317` | `14000` / `14100` / `14200` / `15317` |
| 本机文件根目录 | `.data/files` | `.data/mini/files` |

表中均为默认宿主机端口，RPC 只在 `make dev` 时监听宿主机。Compose 的原版任务副本分配随机回环端口，Mini 使用表中的固定端口。两版的后台入口默认均为 `/admin/`。

使用两个独立目录或 Git worktree，在各自目录执行 `make init`。可以用已有本地分支创建另一个目录，例如在原版仓库执行 `git worktree add ../goseed-mini mini`。已有对应工作区时直接复用。执行 `git worktree list` 确认位置。

- 同一版本的发布分支和开发分支默认共用一个 Compose 项目。`make new` 只调整 Go module，不改变项目名和数据卷。仅换目录无法隔离同版本的两套部署。
- 两版的 MySQL、Redis、文件和观测卷按 Compose 项目隔离。即使数据库逻辑名称相同，也不能共用数据库卷。任务表、调度方式和待处理消息不同，切换 Git 分支不会迁移数据。
- `logs/` 是相对于各工作区的宿主机目录。两版分开初始化，保留各自的登录凭据、密钥和端口。浏览器 Cookie 名也按版本区分。
- 自定义网关、Vite 或 API 地址后，检查 `ADMIN_ALLOWED_ORIGINS` 和 `MEMBER_ALLOWED_ORIGINS`。`make init` 会保留已经填写的来源配置。

`APP_NAMESPACE` 区分 JWT 签发方、受众和 Redis 认证限流键，原版调度锁也使用它。原版默认 `app`，Mini 默认 `app-mini`。共享基础设施时为每个项目和环境配置独立值，例如 `shop-dev`。名称以小写字母开头，最多 48 个字符，可包含小写字母、数字、下划线和短横线。同一部署的所有实例必须一致。变更会使现有访问令牌失效。

库名、账号和队列名独立配置。会员库和会员账号都使用 `项目名_member`，例如 `shop_member`，不能复用系统库或其账号。`QUEUE_NAME` 以小写字母开头，以 `_system` 结尾，例如 `shop_dev_system`。更换数据库或队列前先迁移数据、处理待消费消息。

## 后台访问路径

在 `.env` 中设置 `ADMIN_WEB_PATH=/admin`，执行 `make up`，打开[管理后台](http://127.0.0.1:8088/admin/)。也可用 `/ops/console` 或 `/`。路径段允许英文字母、数字、下划线和短横线，首段不能占用 `api`、`admin-api`、`healthz` 或 `readyz`。两套 API、Cookie Path 和允许来源不随页面路径变化。

只改路径时，`make up` 会按新路径构建前端并重新创建 `admin-web`，网关和 API 无需重启。刷新浏览器后使用新地址。`make web-publish` 和 `make web-rollback` 只处理相同路径的版本。需要恢复旧路径时改回配置并执行 `make up`。

## 日常操作

以下简写固定选择本版项目。后续命令在同一终端运行。

```bash
seed_compose() {
  docker compose --env-file .env -p goseed -f deploy/compose/compose.yaml "$@"
}
seed_compose --profile '*' ps -a
docker volume ls --filter label=com.docker.compose.project=goseed
```

| 操作 | 命令与影响 |
| --- | --- |
| 首次安装、恢复或应用本地配置 | `make up`。缺少镜像时构建，路径未变时复用当前页面 |
| 后端、网关或运行镜像有改动 | `make compose-up`。重建镜像，可能替换运行中的容器。Vue 源码单独发布 |
| 只改 Vue | `make web-publish`，上一版可用 `make web-rollback` 恢复 |
| 查看服务与日志 | `make smoke logs-smoke`、`make logs`，基础设施用 `seed_compose logs --tail=80 mysql redis` |
| 暂停 / 移除本版容器和网络 | `seed_compose --profile '*' stop` / `make compose-down`。保留命名卷、前端版本和日志，恢复用 `make up` |

`make up` 只用于本地开发。它检查项目归属、凭据、端口和允许来源，准备镜像与基础设施，核对两个领域的迁移记录，再启动应用。两个库都为空时才自动迁移和初始化管理员。第一次通过真实网关登录、读取菜单并退出，正常启动不使用初始密码。登录信息只提示配置文件位置。

- 安装中断时保留 `.env`、数据卷和 `.data/installing`，在原目录重试。仅当 MySQL 实例、数据库名和迁移清单匹配时继续。MySQL DDL 可能部分生效，遇到重复列或表请先核对实际结构和迁移记录，避免直接删卷或手工跳过版本。
- 发现其他目录的项目或缺少原凭据时，先确定原有工作区和卷归属，恢复原配置。端口占用时检查 `seed_compose ps` 及本机进程。只改网关端口时也要更新两套允许来源。
- 本机联调用 `make dev`。同版本的本机进程与 Compose 可共用开发数据库，但宿主机 `STORAGE_ROOT` 与容器 `files-data` 默认分开，切换前请核对文件位置。

## 仅发布后台页面

已运行拆分后的 Compose 栈且只修改 `web/admin` 时，从仓库根目录执行 `make web-publish`。构建、类型检查和入口资源校验通过后，脚本原子切换当前和上一版的引用，入口指向 `.data/admin-web/live/current`，再通过[网关](http://127.0.0.1:8088/admin/)逐字节核对入口 HTML、JS 和 CSS。校验失败自动恢复原入口。`make web-rollback` 切回上一版，无需重新构建。重复发布相同内容不挤掉上一版。

`admin-web` 只读挂载整个版本目录。`gateway` 负责分流页面和接口。两条发布命令都不重启容器。HTML 不缓存，后台路径下带内容哈希的 `assets/` 优先读当前版本，找不到时尝试上一版。跨多版未刷新的旧标签页可能需要重新加载。多台主机应分发同一份构建产物，先确保所有实例都能提供新旧资源，再切换入口。单机命令只更新当前工作区。

## 已有环境升级

菜单授权和配置标识涉及数据库变更，升级前安排维护窗口。旧环境若还在使用五位开发初始密码，请先更新环境文件中的 `ADMIN_BOOTSTRAP_PASSWORD`。修改环境文件不会更改已有管理员的密码。检查当前分支、容器组、卷、凭据和回退镜像。使用上面定义的 `seed_compose` 构建新版，暂停入口并等待在途请求和任务完成。停止所有旧版本写入进程，包括宿主机进程。

```bash
seed_compose build
seed_compose stop gateway admin-api app-api system-scheduler system-worker member-rpc system-rpc
make infra-start
# 此时备份 system、member、文件、配置和原凭据，确认备份可恢复后继续
make compose-migrate
make up
make web-publish
```

原版 system 包含 `00010_schedules.sql`、`00011_task_recovery.sql` 和 `00012_setting_dictionary.sql`。新增任务表字段及计划依赖前两项。配置表增加可空的字典引用，原有四种类型的值保持不变。见 [system 迁移](../../services/system/migrations/)、[member 迁移](../../services/member/migrations/)和[字典验证](system-settings.md#启用与验证)。

[00013](../../services/system/migrations/00013_runtime_settings.sql) 一次性写入三项[内置配置](system-settings.md#内置配置)的默认值。已执行此版本的数据库保留后台值。更早版本若存在同名业务键，先解决冲突再重试。

[00014](../../services/system/migrations/00014_menus.sql) 建表，[00015](../../services/system/migrations/00015_seed_menus.sql) 写入初始目录、菜单、按钮与依赖。[00016](../../services/system/migrations/00016_import_menus.go) 在事务内迁移布局、启停状态和角色授权，校验失败时保留原表，排查并修复后重新执行迁移。[00017](../../services/system/migrations/00017_retire_menu_catalog.sql) 移除已迁移的旧表。

[00018](../../services/system/migrations/00018_underscore_codes.sql) 在同一事务内将配置键、字典标识和引用中的点改为下划线，保留原值和 ID。升级前检查同表内替换后是否重名，若有冲突先处理业务键，再执行迁移。同步更新外部使用这些标识的代码，历史审计记录保留原文。

核对账号、角色、菜单、权限及三项配置，验证受限账号的允许与拒绝场景后再开放入口。新增、删除和管理路由的权限需单独授予普通角色。不要混用新旧服务与后台页面。如需整体回退，暂停写入，恢复配套数据库备份、服务镜像和页面。

## 生产发版流程

默认 Compose 每种 API、RPC 和网关只有一个实例，直接重建有中断窗口。单机无法并行部署时，暂停入口写入、等待在途请求结束，再迁移和替换服务。要求持续服务时，需要独立的稳定入口和可并行运行的新旧实例，参考[生产配置](production.md)。

1. **确定版本与回退点**。记录提交、镜像摘要、配置版本、SQL、权限与消息格式的变化。预先验证备份能恢复。先在隔离环境用相同产物演练，保留旧镜像与页面。不要把密钥轮换混入普通升级。
2. **先兼容数据**。一个发布任务执行迁移。先加可空字段或新表，再发布兼容新旧结构的逻辑、回填并校验。删除字段、旧权限或旧消息格式留到回退窗口结束后。无法兼容的变更必须停写并单独演练。
3. **先提供能力再启用调用**。新 RPC、消费者就绪后，依次切 API、任务生产者和 Vue。RabbitMQ 消费者先支持新旧两种消息，再切换生产者。迁移旧队列前先[停止旧 scheduler 和 worker](files-and-tasks.md#升级与多副本部署)，核对待执行计划、outbox、未确认消息和死信。新实例隔离验证 `/readyz`、管理员登录与菜单、会员资料、文件下载和一次可追踪任务。用测试账号，避免修改真实用户。
4. **逐批切流**。先放少量请求到新版本，对比 5xx、延迟、认证失败、队列积压和任务重试。异常时停止扩量，把流量切回兼容的旧版本。若所有副本仍使用同一个固定端口或网段，先解决冲突。DNS 重新解析不能代替健康检查和流量切换。
5. **下线旧版**。先从入口或 RPC 发现列表摘除旧实例，确认不再接收新请求，再发送 SIGTERM。API 和 RPC 开始退出时就绪检查失败，go-zero 预留 2 秒后开始排空，进程等待上限 70 秒，Compose 给 80 秒。长连接和大文件仍可能中断。保留旧资源和日志直到验收完成。
6. **核查结果**。比较发布前后错误率与任务结果，抽查 Trace ID、权限、会员和上传文件。记录实际版本、迁移、验收结果及回退决定。只有数据库、消息和凭据仍兼容时才回切旧镜像，否则先停止写入并修复或按已演练的备份方案恢复。

客户端超时不代表写入失败。先查询业务状态。字典导出可以复用原 `requestKey`，上传重试沿用文件 ID。没有幂等依据的写请求禁止自动重放。后台任务按至少一次投递处理，依靠事务 outbox、租约和业务去重恢复，详见[故障恢复](files-and-tasks.md#故障恢复约定)。排查请求见[日志和链路](observability.md#从一次失败请求定位原因)。
