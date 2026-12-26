# 部署、升级与数据保留

**简体中文** · [English](deployment.en.md)

本页用于已经有工作区的开发者。首次安装请按[快速启动](../../README.md#快速启动)执行。本文命令从仓库根目录运行，使用本版的 `.env.mini`。服务定义见 [Compose](../../deploy/compose/compose.yaml)，环境变量模板见 [.env.example](../../.env.example)。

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

每个部署使用单独的克隆目录或 Git worktree。原版和 Mini 可以使用相同基础名。先在各自目录中执行 `make new MODULE=example.com/team/shop`，再执行 `make up`。若不修改 module，也可以在首次初始化时用 `make init PROJECT_NAME=shop` 指定基础名。

| 首次初始化 | 原版 | Mini |
| --- | --- | --- |
| 保留框架默认值 | `goseed` | `goseed-mini` |
| module 末段为 `shop` | `shop` | `shop-mini` |
| 指定 `PROJECT_NAME=shop-dev` | `shop-dev` | `shop-dev-mini` |

### 命名与首次启动

- `PROJECT_NAME` 从 module 最后一段推导，忽略末尾的 `/v2` 等版本号。显式指定时使用 1 至 20 个小写字母、数字和单个短横线，以字母开头，结尾不能是短横线。`app`、`mini`、`root`、`guest` 和 `-mini` 后缀保留。自动推导遇到保留名或过长名称时附加短摘要。Mini 自动追加版本后缀。
- 自定义环境从 `20000–31999` 中选一组可用的本机端口，跳过已占用的端口组。项目名、端口、允许来源和入口网段写入各自的配置文件。用 `make up` 输出的地址访问。初始化后手工更换网关、Vite 或 API 端口时同步检查 `ADMIN_ALLOWED_ORIGINS` 和 `MEMBER_ALLOWED_ORIGINS`。网段冲突时调整 `INGRESS_PREFIX`，详见[入口网络](production.md)。
- Compose 按项目区分镜像、网络和数据卷，`logs/` 与前端版本保留在各自工作区。浏览器在同一主机的不同端口间共享 Cookie，因此管理员、会员和 Grafana 的 Cookie 也按部署区分。自定义后台默认展示完整项目名并隐藏框架仓库入口。
- 自定义部署默认使用完整项目名作为 `APP_NAMESPACE`，原版和 Mini 内置值分别为 `app` 和 `app-mini`。JWT 签发方、受众、Redis 认证限流键以及原版调度锁使用该值。同一部署的所有实例应保持一致。变更会使现有访问令牌失效。
- 数据库账号、库名和 `QUEUE_NAME` 用下划线替换项目名中的短横线。以 `shop-mini` 为例，系统库为 `shop_mini_system`，会员库和独立账号为 `shop_mini_member`，队列为 `shop_mini_dev_tasks`。共用外部基础设施时还需检查各环境的账号、密码和资源权限。

### 已有环境与防误操作

`make new` 不迁移部署。初始化后以本地配置文件为准，重复 `make init` 保留已填写的值。改变 module 或切换 Git 分支不会迁移数据库和队列。需要第二套环境时使用新目录和新基础名，避免在原目录直接替换项目名、复制密钥或共用数据卷。

项目命令固定使用本版配置和 Compose 文件，忽略外部 `COMPOSE_PROJECT_NAME` 等选择器。启动、停服和维护前会检查容器工作目录以及新建卷和网络上的工作区标记。即使已执行 `make compose-down`，新卷仍绑定原目录。已有卷和网络缺少标记时，项目命令会自动沿用原有标签，避免 Compose 为添加标记而重建资源。请保留原配置与工作区路径。需要迁移目录时，先备份数据库和文件，再在独立项目中恢复。直接调用 Docker 不经过这些检查。

本地部署状态在 `.data/mini/deployment.json`，依次记录准备创建基础设施（`creating`）、已有基础设施（`infra`）和完整部署（`ready`）。记录会关联卷身份，完整部署还会核对 MySQL 实例与两个库名。升级旧环境时保留已有页面目录和配置。发现缺卷、卷被替换、基础设施镜像版本变动或实例不匹配时停止启动，先找回原卷或按[恢复步骤](release.md#恢复和回切)操作。不要通过删除状态文件、运行 `down -v` 或重置凭据来绕过检查。

恢复后，同一份 `.data/mini/deployment.json` 通过 `previous` 字段保留上一组数据的记录，切换时原子更新。项目命令按需生成 `.data/mini/compose-existing.yaml` 来选择卷及复用旧资源标签，无需手工编辑。

## 镜像构建

使用支持 Dockerfile 1.19 语法的 BuildKit。Go 和前端构建阶段在构建主机架构上运行，Go 用 `TARGETOS`、`TARGETARCH` 交叉编译。依赖清单不变时可复用下载层，BuildKit 还会缓存 Go 编译结果和 pnpm store。

Compose 为 worker 和 scheduler 选择 `task` 构建目标。手动构建时指定 `--target task` 和 `--build-arg SERVICE_PATH=services/worker` 或 `services/scheduler`。任务镜像只复制共享包、领域实现和当前进程的代码，新增任务的依赖应放在领域包内，避免引入 API、RPC 入口和管理命令。API 与任务镜像的探针只支持 HTTP，RPC 镜像和宿主机 `bin/probe` 同时支持 HTTP 和 RPC。

## Redis 密码

`make init` 或 `make up` 首次创建 `.env.mini` 时会自动生成 `REDIS_PASSWORD`。若文件已存在，初始化保留已有密码，缺少该项或值为空时沿用无密码模式。手动复制 `.env.example` 的环境也遵循此规则。含空格、`#` 或 `$` 的密码用单引号包裹。生产环境请使用独立随机密码，限制 Redis 网络访问，勿将密码保存到后台系统配置。

Compose 会为 Redis 默认用户配置[密码认证](https://redis.io/docs/latest/operate/oss_and_stack/management/security/acl/)，健康检查自动使用 [REDISCLI_AUTH](https://redis.io/docs/latest/develop/tools/cli/)。Compose 内的 Asynq 与限流共用 Redis，worker 和 scheduler 自动使用同一个密码。宿主机运行时，只有 `QUEUE_HOST`、`QUEUE_PORT` 与 Redis 地址一致才共用密码。连接独立队列实例时单独设置 `QUEUE_PASSWORD`。

升级到当前版本后，单独修改密码可执行 `make up` 重建受影响的容器，原数据卷保留。切换期间连接会短暂中断。宿主机进程需重启，外部 Redis 需在服务端同步修改密码。

## 后台访问路径

在 `.env.mini` 中设置 `ADMIN_WEB_PATH=/admin`，执行 `make up`，打开[管理后台](http://127.0.0.1:8188/admin/)。也可用 `/ops/console` 或 `/`。路径段允许英文字母、数字、下划线和短横线，首段不能占用 `api`、`admin-api`、`healthz` 或 `readyz`。两套 API、Cookie Path 和允许来源不随页面路径变化。

只改路径时，`make up` 会按新路径构建前端并重新创建 `admin-web`，网关和 API 无需重启。刷新浏览器后使用新地址。`make web-publish` 和 `make web-rollback` 只处理相同路径的版本。若切换后的启动检查失败，脚本尝试恢复旧页面和原服务路径。配置文件仍保留目标值，修正后重试或改回旧路径再执行 `make up`。

## 日常操作

以下简写固定选择本版项目。后续命令在同一终端运行。

```bash
seed_compose() {
  python3 scripts/compose.py "$@"
}
seed_compose --profile '*' ps -a
seed_compose --profile '*' volumes
```

| 操作 | 命令与影响 |
| --- | --- |
| 只读检查 | `make preflight` 核对本地部署条件，`make status` 查看配置入口、页面版本、容器与数据状态。MySQL 未运行时迁移检查延至启动 |
| 源码与迁移目标 | `make version`。发布产物见后台「项目信息」 |
| 首次安装、恢复或应用本地配置 | `make up`。缺少镜像时构建，路径未变时复用当前页面 |
| 后端、网关或运行镜像有改动 | `make compose-up`。重建镜像，可能替换运行中的容器。Vue 源码单独发布 |
| 同时重建服务并发布后台 | `make rebuild`。保留现有业务数据，迁移仍需按升级步骤操作 |
| 冷备份与恢复 | [停写与备份](release.md#停机备份) · [新卷恢复与回切](release.md#恢复和回切) |
| 只改 Vue | `make web-publish`，上一版可用 `make web-rollback` 恢复 |
| 查看服务与日志 | `make smoke logs-smoke`、`make logs`，基础设施用 `seed_compose logs --tail=80 mysql redis` |
| 暂停 / 移除本版容器和网络 | `seed_compose --profile '*' stop` / `make compose-down`。保留命名卷、前端版本和日志，恢复用 `make up` |

`make up` 只用于本地开发。它检查项目归属、凭据、端口和允许来源，准备镜像与基础设施，核对两个领域的迁移记录，再启动应用。两个库都为空时才自动迁移和初始化管理员。第一次通过真实网关登录、读取菜单并退出，正常启动不使用初始密码。登录信息只提示配置文件位置。

- 安装中断时保留 `.env.mini`、数据卷和 `.data/mini/installing`，在原目录重试。仅当 MySQL 实例、数据库名和迁移清单匹配时继续。MySQL DDL 可能部分生效，遇到重复列或表请先核对实际结构和迁移记录，避免直接删卷或手工跳过版本。
- 发现其他目录的项目或缺少原凭据时，先确定原有工作区和卷归属，恢复原配置。端口占用时检查 `seed_compose ps` 及本机进程。只改网关端口时也要更新两套允许来源。
- 本机联调用 `make dev`。同版本的本机进程与 Compose 可共用开发数据库，但宿主机 `STORAGE_ROOT` 与容器 `files-data` 默认分开，切换前请核对文件位置。

## 仅发布后台页面

已运行拆分后的 Compose 栈且只修改 `web/admin` 时，从仓库根目录执行 `make web-publish`。构建、类型检查和入口资源校验通过后，脚本原子切换当前和上一版的引用，入口指向 `.data/mini/admin-web/live/current`，再通过[网关](http://127.0.0.1:8188/admin/)逐字节核对入口 HTML、JS 和 CSS。校验失败自动恢复原入口。`make web-rollback` 切回上一版，无需重新构建。重复发布相同内容不挤掉上一版。

`admin-web` 只读挂载整个版本目录。`gateway` 负责分流页面和接口。两条发布命令都不重启容器。HTML 不缓存，后台路径下带内容哈希的 `assets/` 优先读当前版本，找不到时尝试上一版。跨多版未刷新的旧标签页可能需要重新加载。多台主机应分发同一份构建产物，先确保所有实例都能提供新旧资源，再切换入口。单机命令只更新当前工作区。

如果预检发现页面文件被修改，请先保留现场，检查当前版本目录和挂载权限。若上一版完整且后台路径相同，可用 `make web-rollback` 回退并再次执行 `make preflight`。不要直接覆盖同名版本目录，命中构建缓存时新旧产物可能指向同一目录。

## 已有环境升级

升级独立任务进程前，在原版本执行 `make compose-down`，移除包括已退出的 `system-worker` 和 `system-scheduler` 在内的项目容器，保留命名卷。仍在运行的旧进程会阻止新版启动，已退出的容器也会阻止冷备份。如果已经切换代码，先用 `make status` 核对项目和容器。发现旧容器时，回到原版本按下方流程停机备份。

切换代码后，在 `.env.mini` 将两个任务端口的变量名分别改为 `WORKER_PORT` 和 `SCHEDULER_PORT`，沿用原值。Mini 保持单个调度器。保留原项目名、`QUEUE_NAME`、数据库和存储配置，继续消费已有消息。新项目的队列名默认以 `_dev_tasks` 结尾。启动后用 `make smoke` 检查两个进程。

仅在旧版一直用 `make infra-up` 和 `make dev` 联调、从未部署完整应用时，才可用 `make adopt-infra CONFIRM=goseed-mini` 登记原有基础设施卷。自定义项目填写完整的 Compose 项目名。先核对原配置、容器和卷，确认数据库与宿主机文件已有备份。该命令只写本地部署记录，随后按原来的联调方式启动。如果用过完整部署却缺少文件卷，请先恢复原卷，不能用此命令跳过检查。

菜单授权和配置标识涉及数据库变更，升级前安排维护窗口。旧环境若还在使用五位开发初始密码，请先更新环境文件中的 `ADMIN_BOOTSTRAP_PASSWORD`。修改环境文件不会更改已有管理员的密码。检查当前分支、容器组、卷、凭据和回退镜像。先按[本地验收基线](release.md)验证目标版本。暂停入口并等待在途请求和任务完成，停止所有旧版本写入进程，包括宿主机进程。在升级基础设施镜像前使用原版本做[冷备份](release.md#停机备份)。

```bash
make status
make compose-down
make backup
# 复制上一步的 BACKUP=... 设置变量，核对备份并在隔离环境验证恢复
make verify-backup BACKUP="$BACKUP"
# 切换到目标版本，核对原项目、卷和容器，按上文更新任务配置
make status
seed_compose build
make infra-start
make compose-migrate
make preflight
make up
make web-publish
make status
```

Mini 的 system 从 `00009_menu_layout.sql` 直接到 `00012_setting_dictionary.sql`，不包含原版的计划和 RabbitMQ 恢复迁移。保留此编号间隔。配置表增加可空的字典引用，原有四种类型的值保持不变。见 [system 迁移](../../services/system/migrations/)、[member 迁移](../../services/member/migrations/)和[字典验证](system-settings.md#启用与验证)。

[00013](../../services/system/migrations/00013_runtime_settings.sql) 一次性写入三项[默认配置](system-settings.md#默认配置)。已执行此版本的数据库保留后台值。更早版本若存在同名业务键，先解决冲突再重试。

[00014](../../services/system/migrations/00014_menus.sql) 建表，[00015](../../services/system/migrations/00015_seed_menus.sql) 写入初始目录、菜单、按钮与依赖。[00016](../../services/system/migrations/00016_import_menus.go) 在事务内迁移布局、启停状态和角色授权，校验失败时保留原表，排查并修复后重新执行迁移。[00017](../../services/system/migrations/00017_retire_menu_catalog.sql) 移除已迁移的旧表。

[00018](../../services/system/migrations/00018_underscore_codes.sql) 在同一事务内将配置键、字典标识和引用中的点改为下划线，保留原值和 ID。升级前检查同表内替换后是否重名，若有冲突先处理业务键，再执行迁移。同步更新外部使用这些标识的代码，历史审计记录保留原文。

[00019](../../services/system/migrations/00019_setting_permissions.sql) 移除会员限额和操作日志保留天数的两个专用按钮及其角色关联，保留配置值和普通配置授权。原有 `system.setting.update` 角色也能编辑这三项，升级前请复核角色范围。

核对账号、角色、菜单、权限及三项配置，验证受限账号的允许与拒绝场景后再开放入口。新增、删除和管理路由的权限需单独授予普通角色。不要混用新旧服务与后台页面。如需整体回退，暂停写入，恢复配套数据库备份、服务镜像和页面。

## 生产发版流程

默认 Compose 每种 API、RPC 和网关只有一个实例，直接重建有中断窗口。单机无法并行部署时，暂停入口写入、等待在途请求结束，再迁移和替换服务。要求持续服务时，需要独立的稳定入口和可并行运行的新旧实例，参考[生产配置](production.md)。

1. **确定版本与回退点**。记录提交、镜像摘要、配置版本、SQL、权限与消息格式的变化。预先验证备份能恢复。先在隔离环境用相同产物演练，保留旧镜像与页面。不要把密钥轮换混入普通升级。
2. **先兼容数据**。一个发布任务执行迁移。先加可空字段或新表，再发布兼容新旧结构的逻辑、回填并校验。删除字段、旧权限或旧消息格式留到回退窗口结束后。无法兼容的变更必须停写并单独演练。
3. **先提供能力再启用调用**。新 RPC、消费者就绪后，依次切 API、任务生产者和 Vue。Mini 保持单个 scheduler。先停旧调度器再启动新实例，跨过整点时核对当前 UTC 小时的清理任务。新实例隔离验证 `/readyz`、管理员登录与菜单、会员资料、文件下载和一次可追踪任务。用测试账号，避免修改真实用户。
4. **逐批切流**。先放少量请求到新版本，对比 5xx、延迟、认证失败、队列积压和任务重试。异常时停止扩量，把流量切回兼容的旧版本。若所有副本仍使用同一个固定端口或网段，先解决冲突。DNS 重新解析不能代替健康检查和流量切换。
5. **下线旧版**。先从入口或 RPC 发现列表摘除旧实例，确认不再接收新请求，再发送 SIGTERM。API 和 RPC 开始退出时就绪检查失败，go-zero 预留 2 秒后开始排空，进程等待上限 70 秒，Compose 给 80 秒。长连接和大文件仍可能中断。保留旧资源和日志直到验收完成。
6. **核查结果**。比较发布前后错误率与任务结果，抽查 Trace ID、权限、会员和上传文件。记录实际版本、迁移、验收结果及回退决定。只有数据库、消息和凭据仍兼容时才回切旧镜像，否则先停止写入并修复或按已演练的备份方案恢复。

客户端超时不代表写入失败。先查询业务状态。字典导出可以复用原 `requestKey`，上传重试沿用文件 ID。没有幂等依据的写请求禁止自动重放。后台任务按至少一次投递处理，依靠事务 outbox、租约和业务去重恢复，详见[故障恢复](files-and-tasks.md#故障恢复约定)。排查请求见[日志和链路](observability.md#从一次失败请求定位原因)。
