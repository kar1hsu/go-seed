# GoSeed Mini

**简体中文** · [English](README.en.md)

[![CI](https://github.com/kar1hsu/go-seed/actions/workflows/ci.yaml/badge.svg?branch=mini)](https://github.com/kar1hsu/go-seed/actions/workflows/ci.yaml?query=branch%3Amini)

基于 go-zero 的 Go 开发脚手架。管理端和 C 端分别提供 HTTP API，system 与 member 通过 RPC 提供业务能力。后端使用 GORM、MySQL、Redis 和 Casbin，管理后台使用 Vue 3、TypeScript 和 Element Plus。

[快速启动](#快速启动) · [已有环境升级](docs/framework/deployment.md#已有环境升级) · [开发新模块](docs/framework/new-module-guide.md) · [框架文档](docs/framework/README.md) · [项目文档](docs/README.md)

## 选择版本

| 分支 | 队列与调度 | 配置文件 | 后台端口 |
| --- | --- | --- | --- |
| [`main`](https://github.com/kar1hsu/go-seed/tree/main) | RabbitMQ、robfig/cron 和 Redis 锁，支持后台编辑计划和多副本调度 | `.env` | `8088` |
| [`mini`](https://github.com/kar1hsu/go-seed/tree/mini) | Asynq 复用 Redis，单个调度器按 UTC 小时触发清理 | `.env.mini` | `8188` |

两个版本均保留两个 API、两个 RPC、worker 和 scheduler。要在同一台机器上测试两版，按[部署指南](docs/framework/deployment.md#并行运行两版)分别准备工作目录和数据卷。

## 快速启动

在 macOS、Linux 或 WSL 中准备 Git、make、Python 3.10+ 和带 Compose、BuildKit 的 Docker。无需预装 Go、Node.js 或 pnpm。已有数据先看[升级步骤](docs/framework/deployment.md#已有环境升级)。

```bash
git clone --branch mini https://github.com/kar1hsu/go-seed.git goseed-mini
cd goseed-mini
make up
```

打开[管理后台](http://127.0.0.1:8188/admin/)，本地首次登录用 `admin / admin123`。MySQL 地址为 `127.0.0.1:14306`，本地管理账号为 `root / root`。两个业务库使用独立账号和随机密码。首次创建环境文件时也会为 Redis 生成独立的随机密码。默认密码仅供本机开发。

首次执行 `make up` 会初始化两个空库、管理员和权限，再验证页面、登录和日志。可先执行 `make init`，在 `.env.mini` 中设置 `ADMIN_WEB_PATH`、`ADMIN_BOOTSTRAP_PASSWORD` 和 `MYSQL_ROOT_PASSWORD`。已有账号不会随配置修改而重置。更换[后台路径](docs/framework/deployment.md#后台访问路径)后重新执行 `make up`。

| 操作 | 命令 |
| --- | --- |
| [仅发布 Vue，保留上版](docs/framework/deployment.md#仅发布后台页面) | `make web-publish`，回滚用 `make web-rollback` |
| 检查环境、状态与版本 | `make preflight`、`make status`、`make version` |
| 重建服务镜像 / 同时发布 Vue | `make compose-up` / `make rebuild`，可能中断请求 |
| [备份与恢复](docs/framework/release.md#停机备份) | 停写后执行 `make compose-down`、`make backup` |
| 查看宿主机日志 | `make logs`，[Grafana](docs/framework/observability.md#本地集中查询) 默认关闭 |
| 停止并保留数据 | `make compose-down` |

## 使用自己的 Go module

新项目请在首次初始化前设置 module。需要本机安装[指定版本的 Go](tools/versions.env)、make、Python 3.10+、curl 和 unzip。缺少生成器时会自动安装到 `.tools/bin`。

```bash
make new MODULE=example.com/team/shop
make up
```

`make new` 在临时目录更新 module、内部导入、模板和 Protobuf 的 `go_package`，重新生成 API、RPC 并检查依赖。检查通过后写回。也可以用 `MODULE=go-demo`。

首次启动从 module 推导项目名。上例的 Compose 项目和后台名称为 `shop-mini`，端口以启动输出为准。要在另一目录运行同版的第二套环境，首次执行 `make up PROJECT_NAME=shop-dev`。已初始化的配置、凭据和数据卷保留原名。详见[环境隔离](docs/framework/deployment.md#并行运行两版)和[后台品牌配置](web/admin/src/app/project.ts)。

## 本地开发

Go 和生成器版本见 [tools/versions.env](tools/versions.env)，Node.js 与 pnpm 版本见 [package.json](web/admin/package.json)。本机进程与本版容器共用 API 端口，切换前先运行 `make compose-down`。

```bash
make init tools
pnpm --dir web/admin install --frozen-lockfile
make doctor
make infra-up migrate bootstrap
make dev
```

访问 [Vite 管理端](http://127.0.0.1:5273/admin/)。另开终端运行 `make smoke` 检查服务，按 Ctrl+C 结束联调后可用 `make infra-down` 停止基础设施。提交前执行 `make check test build`。发版前运行[完整验收](docs/framework/release.md#发版基线)，其他验证见[开发约定](docs/framework/development-guide.md#验证要求)。

使用 AI 助手时可按需加载 [go-zero 参考资料](docs/framework/ai-development.md)，在项目根目录自行编写 `AGENTS.md`。常规开发、构建和测试均可跳过这一步。

## 内置功能

| 模块 | 能力 |
| --- | --- |
| [管理员](docs/framework/authentication.md) | Ed25519 JWT、刷新轮换、会话撤销与改密 |
| [角色与菜单](docs/framework/authorization.md) | 数据库菜单树、目录与按钮管理、角色授权及 Casbin 策略 |
| [操作日志](docs/framework/operation-audit.md) | 事务审计、变更快照和 Trace ID 查询 |
| [字典与配置](docs/framework/system-settings.md) | 会员注册与登录限额、操作日志保留期、字典单选、JSON 预览和并发编辑保护 |
| [文件与任务](docs/framework/files-and-tasks.md) | 本地或 S3 私有存储、上传预览、字典导出、任务重试和定时清理 |
| [会员样板](docs/framework/member-module.md) | 账号密码注册登录、个人资料、独立会话、后台查询和启停 |

## 许可证

GoSeed 采用 [MIT 许可证](LICENSE)。随项目分发的 goctl 模板保留[原有 MIT 许可证](templates/goctl/LICENSE)。
