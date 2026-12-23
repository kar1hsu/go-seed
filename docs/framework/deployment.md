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

表中均为默认宿主机端口，RPC 只在 `make dev` 时监听宿主机。Compose 的原版任务副本分配随机回环端口，Mini 使用表中的固定端口。两版的后台访问根路径均为 `/`。

使用两个独立目录或 Git worktree，在各自目录执行 `make init`。可以用已有本地分支创建另一个目录，例如在原版仓库执行 `git worktree add ../goseed-mini mini`。已有对应工作区时直接复用。执行 `git worktree list` 确认位置。

- 同一版本的发布分支和开发分支默认共用一个 Compose 项目。`make new` 只调整 Go module，不改变项目名和数据卷。仅换目录无法隔离同版本的两套部署。
- 两版的 MySQL、Redis、文件和观测卷按 Compose 项目隔离。即使数据库逻辑名称相同，也不能共用数据库卷。任务表、调度方式和待处理消息不同，切换 Git 分支不会迁移数据。
- `logs/` 是相对于各工作区的宿主机目录。两版分开初始化，保留各自的登录凭据、密钥和端口。浏览器 Cookie 名也按版本区分。
- 自定义网关、Vite 或 API 地址后，检查 `ADMIN_ALLOWED_ORIGINS` 和 `MEMBER_ALLOWED_ORIGINS`。`make init` 会保留已经填写的来源配置。

## 日常操作

以下简写固定选择本版项目。后续命令在同一终端运行。

```bash
seed_compose() {
  docker compose --env-file .env -p goseed -f deploy/compose/compose.yaml "$@"
}
seed_compose --profile '*' ps -a
docker volume ls --filter label=com.docker.compose.project=goseed
```

| 情形 | 操作 |
| --- | --- |
| 已有容器暂时停用 | `seed_compose --profile '*' stop`。容器和卷均保留 |
| 恢复原有容器 | `seed_compose start`。仅用于已创建且未启用观测的默认栈。启用观测或配置有变更时用 `make compose-up` |
| 重建应用或应用配置 | `make compose-up`。它先启动基础设施，再构建并等待应用就绪 |
| 检查运行状态 | `make smoke logs-smoke`，再打开[管理后台](http://127.0.0.1:8088) |
| 排查日志 | `make logs` 跟踪业务日志，`seed_compose logs --tail=80 mysql redis` 查看基础设施输出 |
| 移除全部容器及网络 | `make compose-down`。保留命名卷和宿主机日志，恢复时执行 `make compose-up` |

`seed_compose start` 复用原容器。`make infra-down` 会停止本版基础设施，正在运行的容器应用也会受影响。

## 已有环境升级

1. 核对 `git branch --show-current`、工作区、配置文件、项目名、镜像和卷。准备好旧版代码、凭据、system/member 两个库的可恢复备份，以及文件卷或 S3 对象备份。需要一致时间点时先暂停写入和任务。仅保留卷无法替代备份。
2. 在新代码目录保留本版原配置文件。执行 `make init` 补齐新增变量。若配置丢失，先从备份恢复原密码和密钥。新生成的值无法自动更新已有数据库、消息服务或 Grafana 卷中的凭据。
3. 在上面定义了 `seed_compose` 的终端执行下列命令。先构建镜像，迁移命令会使用镜像内嵌的新版 SQL。从旧任务队列升级时，按[切换与多副本说明](files-and-tasks.md#升级与多副本部署)先停旧的 scheduler 和 worker。

```bash
make infra-up
seed_compose build
make compose-migrate
make compose-sync-resources
make compose-up
make smoke logs-smoke
```

`make compose-migrate` 对两个领域应用尚未执行的迁移。`make compose-sync-resources` 更新权限目录，保留普通角色的已有授权。首次初始化才需要 `make compose-bootstrap`。新增权限需在角色管理中显式分配给普通角色。

原版 system 包含 `00010_schedules.sql`、`00011_task_recovery.sql` 和 `00012_setting_dictionary.sql`。新增任务表字段及计划依赖前两项。字典迁移增加可空的分类引用，原有四种类型的值保持不变。见 [system 迁移](../../services/system/migrations/)、[member 迁移](../../services/member/migrations/)和[字典验证](system-settings.md#启用与验证)。

本机开发使用 `make migrate`、`make sync-resources` 和 `make dev`。两种启动方式默认使用相同的本版开发数据库，但本机 `STORAGE_ROOT` 和 Compose 的 `files-data` 卷位置不同。切换模式时如需读取原有上传文件，应先让三个文件相关进程指向同一份对象存储。

## 更新后检查

- `make smoke` 确认两个 API 的健康、RPC 调用与任务进程就绪。`make logs-smoke` 通过容器网关验证请求关联和敏感字段过滤。
- 登录原有管理员，核对角色、菜单、字典、配置、文件列表和实际下载。检查任务中心的执行记录、计划状态及副本数量。
- `GRAFANA_ENABLED` 默认关闭，两种状态都保留宿主机日志。配置和临时开关见[可观测性](observability.md#本地集中查询)。
- 升级中断时先记录已应用的迁移、镜像和日志。仅在旧镜像兼容当前表结构时切回。数据恢复应使用验证过的备份，避免删除卷或直接回退已写入新数据的表。对外部署另见[生产配置](production.md)。
