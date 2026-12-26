# 本地验收与数据恢复

**简体中文** · [English](release.en.md)

## 发版基线

在准备发布的每个版本目录独立执行。普通用户仅需[快速启动](../../README.md#快速启动)所列工具。开发验收还需要 [Go、Node.js、pnpm](../../tools/versions.env)、npm、支持 Go 竞态检测的 C 编译器、可用的本机 Docker Unix 套接字和足够的容器磁盘空间。首次安装需要联网。

```bash
make tools
pnpm --dir web/admin install --frozen-lockfile
make browser-tools
make acceptance
```

`make browser-tools` 把固定版本的 Playwright 和 Chromium 无头浏览器安装在项目的 `.tools/browser/`。`make acceptance` 按下表顺序执行，任一步失败即停止。

| 步骤 | 检查内容 |
| --- | --- |
| `make version` | 管理端包版本、当前源码标识、system 和 member 的迁移目标。生产构建可在后台「项目信息」核对源码标识和构建时间。前端有本地更改时标注 `-dirty`，无 Git 元数据时显示 `local` |
| `make check test build` | 文档链接、模块边界、代码生成一致性、静态检查、单元测试、服务与前端构建 |
| 浏览器验收 | 对刚构建的 `dist` 使用本机模拟接口，检查登录、权限、菜单排序、筛选、表格偏好、弹窗、页签和窄屏交互。单独运行 `make test-ui` 会先重建前端 |
| 隔离部署与恢复 | 复制源码到临时目录，使用随机项目名、端口和独立数据卷。通过真实网关验证首次登录、重复启动、Redis 默认认证和切换空密码、自定义密码时的数据保留、网关文件轮转、过期清理与重新写入、页面发布与回滚、迁移不匹配拒绝启动、路径切换失败回退、保留数据重建、冷备恢复和数据回切。结束时按项目和归属标记清理本次测试资源 |

单独运行 `make test-deployment` 只演练部署与恢复。页面发布和回滚时核对网关与 `admin-web` 的容器 ID 和启动时间，并请求上一版独有的脚本，验证旧标签页仍能加载资源。重建、恢复和回切后分别比对两个业务库、Redis、队列存储和文件中的测试数据。

完整验收还会通过 Chromium 登录临时项目的真实后台，逐页核对菜单、列表接口、表格设置与退出登录，再在同一组临时容器内运行 `test-auth`、`test-rbac`、`test-member` 及对应的 HTTP 验收。后者覆盖会话、角色授权、文件上传、导出任务和会员，并启用 Go 竞态检测。密码相关测试在竞态检测下可能需要数分钟。

验收命令不执行 Git 提交、打标签或远端发布。发布前记录提交、镜像摘要、迁移版本和测试结果。按改动范围补跑[外部依赖测试](development-guide.md#验证要求)，例如对象存储、队列和可观测性测试。生产环境按[发版流程](deployment.md#生产发版流程)另行演练。

## 停机备份

仅适用于开发模式下使用本地存储的完整 Compose 部署。先暂停入口、等待在途请求和任务结束，停止 `make dev` 等宿主机写入进程。保留原工作区和配置。

```bash
make status
make compose-down
make backup
```

`make compose-down` 保留命名卷。仅执行 `stop` 仍有容器挂载，备份会拒绝运行。备份完成后复制终端最后一行 `BACKUP=...` 到当前终端，设置下面的 `BACKUP` 变量。原版目录在 `.data/backups/`，Mini 在 `.data/mini/backups/`。

```bash
make verify-backup BACKUP="$BACKUP"
make up
```

- 备份包含 `settings.env`、MySQL 的两个业务库、Redis、容器上传文件卷。原版同时包含 RabbitMQ 数据，Mini 的 Asynq 数据位于 Redis。`manifest.json` 记录项目、版本类型、基础设施镜像、MySQL 身份和文件校验和。
- 备份含明文密码和私钥。仅限当前用户读取，另存加密的异机副本并保留配套代码与镜像。只从可信来源恢复。`verify-backup` 可离线核对文件、权限、SHA-256 和归档结构，仍须在隔离环境验证可恢复性。
- 单独备份宿主机 `STORAGE_ROOT`、外部对象存储、日志、观测数据和前端发布产物。使用 S3 的部署应采用数据库和对象存储配套的备份方案。

## 有计划地变更数据配置

完整部署会登记数据库账号、密码、队列、命名空间、令牌密钥和存储类型。启动、预检或维护时发现配置与当前卷组不匹配，先核对 `make status` 展示的项目和数据代际，找回对应配置。仅修改端口、后台路径或日志组无需确认。

轮换密钥或切换存储前先停写，备份原配置和数据，完成相应的凭据更新、文件迁移或队列排空。核对新配置后单独执行 `make up CONFIRM_DATA_CHANGE="$PROJECT"`，其中 `PROJECT` 是包含版本后缀的完整 Compose 项目名。该命令只在启动验证通过后更新登记，不迁移数据、修改数据库密码或跳过库名、实例和卷检查。失败时先核对运行中的容器和配置，恢复原配置后重新启动，或修正问题再确认。

## 恢复和回切

使用相同版本类型、项目名和基础设施镜像的工作区。先确认目标项目、可用空间和停写状态。保留现有卷需要额外空间。完整旧环境尚无部署记录时，先运行上面的停机备份。若同时存在原卷和恢复卷但部署记录丢失，启动和备份会拒绝猜测当前卷。可从已验证的备份显式恢复到全新卷，现存卷全部保留，这种情况没有自动回切点。已有环境的身份和凭据必须与备份一致。丢失配置时优先找回原文件，空工作区按原基础名指定 `PROJECT_NAME`，不要先生成新凭据。

以下示例使用原版默认项目，Mini 改为 `PROJECT=goseed-mini`。自定义基础名 `shop` 对应 `shop` 或 `shop-mini`。`BACKUP` 指向要恢复的备份目录，`CONFIRM` 必须精确匹配完整项目名。

```bash
PROJECT=goseed
make verify-backup BACKUP="$BACKUP"
make compose-down
make restore BACKUP="$BACKUP" CONFIRM="$PROJECT"
make preflight
make up
make status
```

全新工作区没有容器和配置时跳过 `compose-down`。例如恢复自定义项目可执行 `make restore PROJECT_NAME=shop BACKUP="$BACKUP" CONFIRM="$PROJECT"`，缺失的配置文件从备份恢复。已有配置文件不会被覆盖。

异机恢复后，在首次 `make preflight` 前检查配置中的 `LOG_GID`。若新机器的当前用户不属于原日志组，请改为该用户所属的非 root 组编号。可用 `id -G` 查看可选组。已有日志目录应允许对应组写入。

恢复使用一组新卷，全部解包和检查完成后才切换部署记录。原卷继续保留。中断后可能留下未启用的新卷，请核对项目、卷名和部署记录，避免误删。启动后检查管理员登录、菜单授权、会员、任务和样本文件下载，确认无误再放开写入。新旧卷中的写入不会自动合并。

仅在完整旧卷没有部署记录、旧卷损坏而无法制作本机备份时，可在确认已有可信的异机备份后执行 `make restore BACKUP="$BACKUP" CONFIRM="$PROJECT" WITHOUT_ROLLBACK=1`。该操作仍校验备份和项目归属，保留损坏的卷，无法自动回切到这些卷。恢复、回切和登记旧版基础设施时，`CONFIRM` 与 `WITHOUT_ROLLBACK` 仅接受本次 `make` 命令行传入的参数。

如需切回恢复前的完整卷组，先停写并保存恢复后产生的数据。使用恢复前单独保存的原配置，回切会核对原卷登记的库名、账号、令牌密钥、命名空间和队列配置。原卷完整且身份匹配时可执行一次回切。

```bash
make compose-down
make restore-rollback CONFIRM="$PROJECT"
make preflight
make up
make status
```

回切只选择上一次恢复前的卷组。代码、镜像、配置和页面需与所选数据版本匹配。没有历史部署记录时无法自动回切。
