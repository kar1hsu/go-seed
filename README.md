# GoSeed Mini

[![CI](https://github.com/kar1hsu/go-seed/actions/workflows/ci.yaml/badge.svg?branch=mini)](https://github.com/kar1hsu/go-seed/actions/workflows/ci.yaml?query=branch%3Amini)

基于 go-zero 的 Go 开发脚手架。管理端和 C 端分别提供 HTTP API，system 与 member 通过 RPC 提供业务能力。后端使用 GORM、MySQL、Redis 和 Casbin，管理后台使用 Vue 3、TypeScript 和 Element Plus。

[快速启动](#快速启动) · [已有环境升级](docs/framework/deployment.md#已有环境升级) · [开发新模块](docs/framework/new-module-guide.md) · [框架文档](docs/framework/README.md) · [项目文档](docs/README.md)

## 选择版本

| 分支 | 队列与调度 | 配置文件 | 后台端口 |
| --- | --- | --- | --- |
| `main` | RabbitMQ、robfig/cron 和 Redis 锁，支持后台编辑计划和多副本调度 | `.env` | `8088` |
| `mini` | Asynq 复用 Redis，单个调度器按 UTC 小时触发清理 | `.env.mini` | `8188` |

两个版本均保留两个 API、两个 RPC、worker 和 scheduler。要在同一台机器上测试两版，按[部署指南](docs/framework/deployment.md#并行运行两版)分别准备工作目录和数据卷。

## 快速启动

在 macOS、Linux 或 WSL 中准备 Git、make、Python 3.10+ 和带 Compose、BuildKit 的 Docker。无需预装 Go、Node.js 或 pnpm。已有数据先看[升级步骤](docs/framework/deployment.md#已有环境升级)。

```bash
git clone --branch mini https://github.com/kar1hsu/go-seed.git goseed-mini
cd goseed-mini
make up
```

打开[管理后台](http://127.0.0.1:8188/admin/)，本地首次登录用 `admin / admin`。MySQL 地址为 `127.0.0.1:14306`，本地管理账号为 `root / root`。两个业务库使用独立账号和随机密码。默认密码仅供本机开发。

首次执行 `make up` 会初始化两个空库、管理员和权限，再验证页面、登录和日志。可先执行 `make init`，在 `.env.mini` 中设置 `ADMIN_WEB_PATH`、`ADMIN_BOOTSTRAP_PASSWORD` 和 `MYSQL_ROOT_PASSWORD`。已有账号不会随配置修改而重置。更换[后台路径](docs/framework/deployment.md#后台访问路径)后重新执行 `make up`。

| 操作 | 命令 |
| --- | --- |
| [仅发布 Vue，保留上版](docs/framework/deployment.md#仅发布后台页面) | `make web-publish`，回滚用 `make web-rollback` |
| 重建本地服务镜像 | `make compose-up`，可能中断请求 |
| 查看宿主机日志 | `make logs`，[Grafana](docs/framework/observability.md#本地集中查询) 默认关闭 |
| 停止并保留数据 | `make compose-down` |

## 使用自己的 Go module

在克隆目录执行以下命令。需要本机安装[指定版本的 Go](tools/versions.env)、make、Python 3.10+、curl 和 unzip。缺少生成器时会自动安装到 `.tools/bin`。

```bash
make new MODULE=go-demo
go list -m
```

也可以直接指定 `MODULE=example.com/team/shop`。脚本在临时目录更新 [go.mod](go.mod)、内部导入、模板和 Protobuf 的 `go_package`，重新生成 API 与 RPC 代码并检查依赖。检查通过后写回，重复指定相同路径会直接退出。

`make new` 只更新 Go module 及其引用。后台展示名和仓库链接在 [project.ts](web/admin/src/app/project.ts) 设置。新项目首次启动前可在本地配置中设置 `APP_NAMESPACE`、数据库名和 `QUEUE_NAME`，参见[环境隔离](docs/framework/deployment.md#并行运行两版)。

## 本地开发

Go 和生成器版本见 [tools/versions.env](tools/versions.env)，Node.js 与 pnpm 版本见 [package.json](web/admin/package.json)。本机进程与本版容器共用 API 端口，切换前先运行 `make compose-down`。

```bash
git submodule update --init --recursive  # 获取开发用的 AI 参考资料
make init tools
pnpm --dir web/admin install --frozen-lockfile
make doctor
make infra-up migrate bootstrap
make dev
```

访问 [Vite 管理端](http://127.0.0.1:5273/admin/)。另开终端运行 `make smoke` 检查服务，按 Ctrl+C 结束联调后可用 `make infra-down` 停止基础设施。提交前执行 `make check test build`，其他验证见[开发约定](docs/framework/development-guide.md#验证要求)。

## 内置功能

| 模块 | 能力 |
| --- | --- |
| [管理员](docs/framework/authentication.md) | Ed25519 JWT、刷新轮换、会话撤销与改密 |
| [角色与菜单](docs/framework/authorization.md) | Casbin 授权、菜单和按钮权限、菜单树分组、排序、改名、图标与显隐 |
| [操作日志](docs/framework/operation-audit.md) | 事务审计、变更快照和 Trace ID 查询 |
| [字典与配置](docs/framework/system-settings.md) | 会员注册与登录限额、操作日志保留期、字典单选、JSON 预览和并发编辑保护 |
| [文件与任务](docs/framework/files-and-tasks.md) | 本地或 S3 私有存储、上传预览、字典导出、任务重试和定时清理 |
| [会员样板](docs/framework/member-module.md) | 账号密码注册登录、个人资料、独立会话、后台查询和启停 |
