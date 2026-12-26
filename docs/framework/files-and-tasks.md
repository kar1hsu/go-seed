# 文件、队列与定时任务

**简体中文** · [English](files-and-tasks.en.md)

本版使用私有文件存储、MySQL 事务 outbox 和 RabbitMQ。admin-api 流式收发内容，system-rpc 校验权限并管理元数据、任务与计划。scheduler 负责登记到期任务，worker 同时负责可靠投递与消费。领域用例只在 `services/system/internal` 内共享。

## 后台入口

| 页面 | 适用操作 |
| --- | --- |
| `/system/files` | 上传、预览、下载和删除本人私有文件 |
| `/system/tasks` | 查询执行结果、申请字典导出、重试失败任务 |
| `/system/schedules` | 管理已注册类型的定时计划，查看最近任务 |

文件及任务 HTTP 路径以 `/admin-api/v1` 开头。下文省略该前缀时，从 `/system/` 开始。所有写请求都需要管理员身份和 `X-CSRF: 1`。授权说明见[角色管理](authorization.md)，完整请求结构见[管理端契约](../../apps/admin/api/desc/system/files.api)。

## 文件上传与下载

1. `POST /admin-api/v1/system/files` 提交 `{ "name": "notes.txt", "size": 5, "contentType": "text/plain" }`，返回 201 与 `data.record.id`。
2. `PUT /admin-api/v1/system/files/{id}/content` 以 `application/octet-stream` 上传原始字节。请求必须带 Bearer 和 `X-CSRF: 1`。
3. API 通过 RPC 校验上传人的当前会话、权限、文件归属及有效期，随后写入不可覆盖的存储对象。RPC 从存储重新读取大小、实际类型和 SHA-256，原子提交可用状态与上传审计。
4. `GET /admin-api/v1/system/files/{id}/content` 校验当前登录和归属后返回 attachment。成功响应是二进制，不套 JSON envelope。内容强制 `application/octet-stream`、`nosniff` 与 `private, no-store`。
5. `DELETE /admin-api/v1/system/files/{id}` 返回 202。在同一事务标记不可下载、创建删除任务、写 outbox 与审计。物理对象由 worker 幂等删除。

文件单个上限 **10 MiB**，不允许空文件。支持 PNG、JPEG、PDF、纯文本、CSV、JSON、ZIP。JSON 还验证语法。文件名和审计目标名称均最长 180 字符，不接受路径分隔符或控制字符。声明类型和实际内容不匹配时拒绝完成上传。这不是恶意文件扫描服务。

上传记录有效期一小时。失败后原页面的“重试上传”复用文件 ID。若对象已成功写入但完成回执丢失，会验证并完成已有对象，不替换内容。刷新页面后重新选择文件会创建新记录。超过 24 小时的未完成上传、失败导出的残留文件及临时上传文件由定时清理回收，每次最多处理 200 个元数据对象。

所有文件按管理员本人隔离，超级管理员也不能下载其他管理员的文件。`system.file.read/upload/delete` 是独立权限。上传和删除依赖读取权限。导出文件下载还要求当前 `system.task.export` 权限。对象键只在内部 RPC 中流转，不返回前端。不把存储目录作为静态站点公开。

后台文件列表提供预览弹窗：PNG/JPEG 支持查看、缩放和旋转，PDF 使用固定版本 [PDF.js](https://mozilla.github.io/pdf.js/) 6.4.299 在页面内渲染，支持翻页和缩放，TXT/CSV/JSON 以纯文本展示（最多前 256 KiB，超出时提示下载完整文件）。ZIP 显示下载提示。加密或无法解析的 PDF 提示下载后查看。预览通过同一个带 Bearer 的内容接口读取，不生成公开地址。关闭弹窗、离开页面或权限失效时取消请求、清空内容并释放 Blob URL。文本按文字转义显示，不执行 HTML 或脚本。PDF 仅绘制页面，不激活文档脚本、表单或外部链接。渲染器按需加载，worker、字体和字符映射资源由本站提供，不使用第三方在线预览服务。`pnpm dev/build` 自动从锁定依赖准备被 Git 忽略的 `public/pdfjs/` 资源，关闭预览会销毁文档与 worker。

原始文件名保留在元数据中，用于列表、预览标题和下载文件名。实际存储键按 **`YYYYMMDD/随机文件名`** 生成，例如 `20261030/7c8f91b2d3e44a56b7c8d9e0f1a2b3c4`。日期由记录创建时间转换到统一 `TZ` 配置的时区后生成，默认 `Asia/Shanghai`。导出文件名中的日期和时间也使用该时区。数据库时间和接口时间仍为 UTC。文件名由服务端 `crypto/rand` 生成 16 字节随机数并编码为 32 位十六进制字符串，不带原始名称或扩展名。上传与任务导出都使用该规则，本地磁盘自动创建单层日期目录，S3 使用同样的对象前缀。上传同名文件会产生独立记录和对象，不覆盖已有文件。

新环境和已有环境都须执行迁移 `00008_file_date_paths.sql`，将 `files.object_key` 扩展至 `VARCHAR(64)`。已有的 32 位平铺键继续支持上传重试、读取和删除，时区改变后也按已保存的键读取，无需移动旧文件。不自动回滚缩短字段，以免截断日期路径。

## 存储配置

`STORAGE_DRIVER=local` 使用 `STORAGE_ROOT`，本机默认 `.data/files`。Compose 使用命名卷 `files-data`，挂载到 admin-api、system-rpc 和 worker 的同一路径。不同主机上的独立本地目录不能互通。多主机部署使用共享文件系统或 S3。

`STORAGE_DRIVER=s3` 使用 S3 兼容协议，MinIO Go SDK 固定为 7.0.95。配置 `S3_ENDPOINT`（host:port，不带协议）、`S3_BUCKET`、`S3_ACCESS_KEY`、`S3_SECRET_KEY`、`S3_SECURE` 和 `S3_REGION`。预先创建私有 bucket，给进程对象读、写、删除与 bucket 检查权限。凭证仅放部署环境。三个进程必须指向同一个 bucket。

本地写入先落临时文件、同步数据，再原子链接到随机对象键。S3 使用单次 PutObject 和 `If-None-Match: *`，兼容服务必须支持条件写。已有对象返回冲突，不能覆盖。传输采用受限磁盘临时文件，避免把文件正文放进 JSON/protobuf，也不把完整内容作为日志。

## 异步任务

[任务定义](../../services/system/internal/task/task.go)中的业务类型如下。

| 类型 | 用途 |
| --- | --- |
| `system.dictionary_export.v1` | 导出字典与字典项为 UTF-8 BOM CSV，结果进入自己的文件列表 |
| `system.file_delete.v1` | 可靠删除对象与更新元数据状态 |
| `system.upload_cleanup.v1` | 清理过期上传、失败导出残留及待删除对象 |

任务中心展示本人任务及系统清理任务，包含状态、次数、安全错误信息、时间和 Trace ID。详情为打开时的快照。列表每 5 秒刷新。系统任务仅超级管理员可以人工重试。

`POST /system/tasks/dictionary-export` 接受客户端生成的 UUID v4 `requestKey`。同一管理员和 key 只产生一个任务，返回 202。网络异常可用原 key 重试。导出要求 `system.task.export`、字典读取、文件读取及任务读取权限。创建新导出使用新 key。后台页面会保留失败请求的 key 以防重复创建。

导出执行前及提交结果前重新查询账号状态和权限，不保存长期用户 token。退出会话不取消已授权任务。禁用账号或撤销导出相关权限会阻止结果提交和后续下载。一次最多 1000 个字典、10000 个字典项和 10 MiB。超限失败，不静默截断。CSV 单元格防范公式前缀。崩溃后已有不可变结果被复用，重试不是重新生成当前数据快照。

### 可靠投递与重试

任务、outbox 和人工操作审计在同一个 MySQL 事务提交。RPC 受理任务时不依赖 RabbitMQ 在线。worker 每秒扫描到期的 outbox，发送可路由的持久化消息并等待发布确认。消息类型为 `system.execute.v1`，正文仅含任务 ID 和 generation。任务进入终态时才在同一事务删除 outbox。

| 状态 | 恢复规则 |
| --- | --- |
| 已预留，未收到发布确认 | 投递租约 30 秒，到期后其他副本可重新投递 |
| 已确认，尚未领取 | 等待 10 分钟后再补投，避免正常积压期间每 30 秒复制消息 |
| 已领取 | 仅在执行租约过期后接管。以 MySQL UTC 时钟计算两分钟租约，每 20 秒续租，单次处理最长 50 秒 |
| 业务失败 | 可恢复错误按指数退避，最多五次业务尝试。权限失效、无效参数和超限直接失败 |

worker 分别维护发布、消费连接，两路都就绪才通过探针。发布超时只重建发布连接。消费连接中断时，正在执行的任务仍可在业务期限内保存结果。主队列和 `.dead` 使用持久化 quorum queue，消费并发数限制未确认消息数。数据库保存完成后手动确认。格式或版本错误直接进入死信队列。处理结果无法保存时，根据 `x-delivery-count` 分别等待 1、2、4 秒再请求重投，第四次失败将该消息送入死信队列。该上限只限制同一条消息，未完成的业务任务仍由 outbox 恢复。

每次领取在事务内锁定任务行。执行外部操作前和写回结果时检查 generation、执行次数及有效租约。数据库拒绝过期执行者回写，无法撤回外部存储已经执行的操作。业务按至少一次投递设计，依靠唯一键、不可覆盖写入和幂等删除处理重放。

`POST /system/tasks/{id}/retry` 需要 `system.task.retry`，仅允许失败任务，返回 202。在事务中重置尝试次数、增加 generation、重建 outbox 并写审计。导出仍需原权限。失败导出文件已被清理时会分配新对象键。

## 定时调度与生命周期

后台「系统管理 → 定时任务」管理计划，「任务中心」查看执行记录。内置计划默认整点执行，可改期或停用，禁止删除。自定义计划停用后可以删除，已提交任务仍会执行，任务快照保留原计划名、触发方式和计划时间。多个计划即使任务类型相同也分别登记。

| 接口（前缀 `/admin-api/v1/system`） | 权限 | 行为 |
| --- | --- | --- |
| `GET /schedules` | `system.schedule.read` | 按名称、类型编码、状态筛选，返回已注册类型和调度时区 |
| `POST /schedules` | `system.schedule.create` | 新建命名计划，名称唯一，类型须已注册 |
| `PUT /schedules/{id}` | `system.schedule.update` | 编辑名称、Cron、启停及补跑策略，任务类型固定 |
| `DELETE /schedules/{id}?revision=…` | `system.schedule.delete` | 删除已停用的自定义计划 |
| `POST /schedules/{id}/run` | `system.schedule.run` | 启用中可手动执行，返回 202，同一管理员对同一计划重复提交相同 UUID v4 `requestKey` 只生成一条任务 |

修改、删除和手动执行校验 `revision`，旧版本返回 409。人工操作和审计在同一事务提交。手动执行不改变下次时间，自动触发不改变编辑版本。查看任务详情另需 `system.task.read`。

- Cron 使用 robfig/cron 的五段格式（分、时、日、月、星期），如 `0 2 * * *` 表示服务时区每天 02 点。禁止秒字段、`@every` 和单独指定时区。仅允许注册的无用户参数任务，当前提供 `system.upload_cleanup.v1`，包括过期文件清理及[操作日志保留策略](system-settings.md#默认配置)。字典导出、删除文件仍由业务入口发起。
- 所有 scheduler 启动时立即扫描，此后每 5 秒按数据库 UTC 时钟扫描最多 100 条到期记录。按项目、环境、领域、库、计划 ID 和计划时刻竞争 Redis 锁，租期 10 秒，扫描超时 4 秒。获锁后以 `FOR UPDATE` 重新读取计划，核对启用状态和游标，在一个事务中写入唯一任务、outbox、最近任务 ID 和下次时间。过期持有者不能释放新锁，Redis 不可用时不绕过锁执行。
- 计划类型不受支持、Cron 无效等登记错误会保留原计划时刻，记录 `lastError` 和 `retryAfter`，一分钟后再试。退避期间不占用扫描名额。管理端显示原因和重试时间。保存修改、停用或成功推进游标会清除错误，旧副本无法覆盖较新的编辑。
- 错过的分钟按 `once` 合并补跑一次或按 `skip` 跳过。如果恢复当分钟也到期，执行当分钟一次。重新启用或改期从新的下次时间开始。所有进程共享 `TZ`，数据库和接口时间均为 UTC。相同计划时刻只登记一次，执行端仍须允许重复投递。不同计划、不同时间或手动触发的任务允许并发。

## 升级与多副本部署

从 Asynq 切换到 RabbitMQ 时，先停止旧 scheduler 和 worker，按[部署指南](deployment.md#已有环境升级)迁移并核对角色授权。未完成的持久任务从 `task_outbox` 恢复，内置小时计划沿用旧去重键。旧 Redis 队列不再消费，无需清空 Redis。

同一环境的任务副本须共享 MySQL、Redis、队列名、虚拟主机、时区和对象存储。在 `.env` 中保存两个副本数，默认各为 1。以下示例各启用两个副本。

```dotenv
WORKER_REPLICAS=2
SCHEDULER_REPLICAS=2
```

运行 `make up` 即可应用副本配置和 `GRAFANA_ENABLED` 开关。临时执行 `make observability-up` 也读取相同副本配置。临时指定 `--scale` 只影响当次命令。运行 `make smoke` 核对数量及每个副本的健康状态。

完成[已有环境升级](deployment.md#已有环境升级)后，确认 MySQL、Redis、RabbitMQ 和文件存储可用，再按需单独更新任务进程。

```bash
python3 scripts/compose.py up -d --build --no-deps --wait worker scheduler
```

`make dev` 使用本机进程，worker 和 scheduler 默认分别监听 19201、19202。Compose 自动分配回环端口，`make smoke` 会发现各副本。开发栈中的 RabbitMQ、Redis、MySQL 都是单节点。生产环境需规划独立的高可用部署、存储和备份。配置 `RABBITMQ_HOST`、`RABBITMQ_PORT`、`RABBITMQ_USER`、`RABBITMQ_PASSWORD`、`RABBITMQ_VHOST`、`RABBITMQ_TLS` 和 `QUEUE_NAME`。默认项目使用 `goseed_dev_tasks`。自定义队列名按[项目名](deployment.md#并行运行两版)生成，不同环境使用独立凭证及队列名。Compose 中的内部地址和明文端口仅对应自带的开发服务。

更多操作见[已有环境升级](deployment.md#已有环境升级)和[排查请求](observability.md#从一次失败请求定位原因)。

## 扩展与验证

**已有领域添加任务**

1. 在[任务协议](../../services/system/internal/task/task.go)定义持久化的类型码，在[领域任务注册表](../../services/system/internal/application/jobs/registry.go)绑定处理函数。沿用 `system.execute.v1` 的任务只增加业务类型。任务 ID 和 generation 用来查找并校验当前记录。
2. 业务写入、任务与 outbox 在同一事务中提交。执行外部操作前校验权限和当前尝试，按稳定业务键处理重放。消息中只携带必要标识。
3. 只有无需用户身份或输入参数的任务才能设置 `scheduleName`。后台可选项、计划保存、手动执行与到期扫描共享同一份声明。字典导出和文件删除只接受原有业务入口发起。

**接入新领域**

- 参考 [system/jobs](../../services/system/jobs/)，在 `services/<领域>/jobs` 返回 `taskx.WorkerModule`，按需返回 `taskx.ScheduleSource`。使用独立的版本化消息类型、投递 ID 前缀和本领域数据库连接。只消费消息的模块可省略 `Dispatch`。
- 在[统一清单](../../services/internal/jobs/registry.go)把模块传给 `taskx.NewWorker` 和 `taskx.NewScheduler`。只为需要的进程注入配置和连接，保留各自的就绪检查与资源释放。无需新建一组进程。
- 注册表在启动时检查重复名称、冲突的消息类型及缺失的处理器。worker 按完整类型匹配，未知消息进入死信队列。先发布消费者，再发布新消息的生产者与调度器。

**验证**

- `make test`：存储原子性/大小边界/S3 条件请求、内容验证、CSV 公式处理及现有回归。
- `make test-storage`：本地存储并发与 S3 条件请求协议测试。配置独立测试服务的 `GOSEED_S3_TEST_ENDPOINT/ACCESS/SECRET` 后额外运行真实 S3 上传/读取/冲突/删除，临时 bucket 以随机名称创建并清理。未配置时明确跳过实服务测试，不操作生产 bucket。
- `make test-rbac`：独立临时 MySQL 库。文件归属、事务审计回滚、重复提交/消费、慢任务续租、过期接管、并发删文件、部分失败、计划退避、确认后补投、撤权、人工重试、多副本调度竞争、Redis 锁到期接管、真实 RabbitMQ 确认、重投、死信、重连和停机。测试使用唯一队列名，结束后仅删除自身队列和死信队列。
- `make test-task-recovery` 在独立的随机 Compose 项目中构建双 worker 和双 scheduler，使用临时凭证、专用网络和数据卷，无宿主机端口。重复部署后分别停启 RabbitMQ、Redis，在清理中途强制终止 worker，等待真实租约到期，核对执行次数、100 个实际文件、对应元数据和 outbox。结束时移除该测试项目的容器、卷和应用镜像。
- `make rbac-smoke`：运行中的上传、私有下载、HTTP 状态、导出、worker 处理、删除、计划管理及冲突与权限校验。

官方依据：[RabbitMQ 消息确认](https://www.rabbitmq.com/docs/confirms)、[Quorum 队列重投计数](https://www.rabbitmq.com/docs/quorum-queues#poison-message-handling)、[robfig/cron](https://pkg.go.dev/github.com/robfig/cron/v3)、[Redis 分布式锁](https://redis.io/docs/latest/develop/clients/patterns/distributed-locks/)、[S3 条件写](https://docs.aws.amazon.com/AmazonS3/latest/API/API_PutObject.html)。

## 故障恢复约定

数据库用条件更新竞争 outbox 的 delivery 版本，MessageId 为 `job-<id>-<generation>-delivery-<delivery>`。执行领取也会递增版本，迟到的发布确认无法覆盖后续业务重试。序号可能跳号，重复投递不消耗业务 attempts。

手动删除和定时清理共用文件领取逻辑，存在待执行或执行中的显式删除任务时，清理任务跳过该文件。文件租约与执行批次绑定，存储操作在事务外完成。某个对象删除失败时，继续处理本批其余对象，失败文件延后一小时再扫描。本次清理会标为失败并显示原因。即使立刻手动重试，也不会因为失败文件尚在退避期而误报成功。

下载路由单独关闭 go-zero 响应缓冲，按 32 KiB 流式输出。存储上下文和 HTTP 写期限均为 60 秒。上传仍有原超时保护。Nginx 关闭代理响应缓冲。管理 API 在最外层收尾上传请求体，拒绝上传后最多丢弃 10 MiB + 1 字节、最多等待 5 秒，避免未读请求体触发 TCP reset，导致网关把 401/403 替换为 502。

worker 收到进程退出信号后等待在途任务的宽限期为 8 秒，go-zero WaitTime 为 20 秒，Compose stop_grace_period 为 30 秒。健康端口监听失败以非零状态退出。服务配置自动重启。worker 不持有 JWT 签名密钥，只按数据库当前身份和权限执行持久化任务。

S3 上传缓存在 `STORAGE_ROOT/.spool`，admin-api 启动及每小时清理自身目录内超过 24 小时的残留。worker 同样清理自身存储目录。进程分布在不同主机时不依赖 worker 访问 API 的临时目录。
