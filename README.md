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

首次部署需要 Git、make、Python 3.10+、Docker 和 Compose v2+。已有数据请先按[升级步骤](docs/framework/deployment.md#已有环境升级)备份。

```bash
git clone --branch mini --recurse-submodules https://github.com/kar1hsu/go-seed.git goseed-mini
cd goseed-mini
make init                 # 准备 .env.mini 和日志目录
make compose-up           # 构建镜像并启动服务
make compose-migrate      # 迁移两个领域的数据库
make compose-bootstrap    # 初始化管理员，同步权限
make smoke logs-smoke     # 检查服务和日志
```

打开[管理后台](http://127.0.0.1:8188)，使用 `admin` 和 `.env.mini` 中的 `ADMIN_BOOTSTRAP_PASSWORD` 登录。重复初始化会保留已修改的密码。

`make logs` 跟踪宿主机 `logs/` 下的日志。[Grafana](docs/framework/observability.md#本地集中查询) 默认关闭。`make compose-down` 移除本版容器和网络，保留命名卷和日志。

## 使用自己的 Go module

在克隆目录执行以下命令。需要本机安装[指定版本的 Go](tools/versions.env)、make、Python 3.10+、curl 和 unzip。缺少生成器时会自动安装到 `.tools/bin`。

```bash
make new MODULE=go-demo
go list -m
```

也可以直接指定 `MODULE=example.com/team/shop`。脚本在临时目录更新 [go.mod](go.mod)、内部导入、模板和 Protobuf 的 `go_package`，重新生成 API 与 RPC 代码并检查依赖。检查通过后写回，重复指定相同路径会直接退出。

GoSeed 是框架名。`make new` 保留文档、Git 远端、协议标识和部署配置，不会创建独立的数据卷。后台展示名和仓库链接在 [project.ts](web/admin/src/app/project.ts) 设置。

## 本地开发

Go 和生成器版本见 [tools/versions.env](tools/versions.env)，Node.js 与 pnpm 版本见 [package.json](web/admin/package.json)。本机进程与本版容器共用 API 端口，切换前先运行 `make compose-down`。

```bash
make init tools
pnpm --dir web/admin install --frozen-lockfile
make doctor
make infra-up migrate bootstrap
make dev
```

访问 [Vite 管理端](http://127.0.0.1:5273)。另开终端运行 `make smoke` 检查服务，按 Ctrl+C 结束联调后可用 `make infra-down` 停止基础设施。提交前执行 `make check test build`，其他验证见[开发约定](docs/framework/development-guide.md#验证要求)。

## 内置功能

| 模块 | 能力 |
| --- | --- |
| [管理员](docs/framework/authentication.md) | Ed25519 JWT、刷新轮换、会话撤销与改密 |
| [角色与菜单](docs/framework/authorization.md) | Casbin 授权、菜单和按钮权限、菜单树分组、排序、改名、图标与显隐 |
| [操作日志](docs/framework/operation-audit.md) | 事务审计、变更快照和 Trace ID 查询 |
| [字典与配置](docs/framework/system-settings.md) | 字典单选、文本、整数、布尔、JSON 预览和并发编辑保护 |
| [文件与任务](docs/framework/files-and-tasks.md) | 本地或 S3 私有存储、上传预览、字典导出、任务重试和定时清理 |
| [会员样板](docs/framework/member-module.md) | 账号密码注册登录、个人资料、独立会话、后台查询和启停 |
