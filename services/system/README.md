# System 领域服务

system 领域实现独立的 `system-rpc`、GORM MySQL 连接池和 Redis 客户端。`internal/application/health` 持有依赖就绪用例，`internal/application/auth` 持有管理员认证与会话用例，RPC logic 负责协议适配。`internal/application/management` 实现管理员与角色管理，`internal/authorization` 从关系表和主库版本构建 Casbin 快照。认证与权限表使用版本化 SQL 迁移，异步任务按后续阶段接入。

从仓库根目录按 [README](../../README.md) 启动。单独启动时先注入 `.env` 环境变量：

```bash
go run ./services/system/rpc -f services/system/rpc/etc/system.yaml
# make build-go 后
bin/probe -rpc 127.0.0.1:19001          # 标准 gRPC Health 存活检查
bin/probe -rpc 127.0.0.1:19001 -ready   # 加上 MySQL/Redis 检查
```

配置见 [rpc/etc/system.yaml](rpc/etc/system.yaml)：`SYSTEM_RPC_HOST/PORT`、`MYSQL_*`、`REDIS_HOST/PORT`。本地端口 19001，容器内部 9001。MySQL 连接池默认最大 20、空闲 5、最大生命周期 30 分钟，UTC 时间和 utf8mb4；应用通过 GORM 使用该连接池，schema 由显式执行的 `make migrate` 修改。

依赖延迟连接允许进程在数据库故障时存活；`CheckReady` 会实际检查依赖并返回 Unavailable。就绪检查上限 1.5 秒，保留调用方更短的 deadline。Redis 采用 go-zero 自带客户端与连接管理，禁止新增全局可变连接。

协议见 [rpc/RPC.md](rpc/RPC.md)。运行 `go test ./services/system/...` 检查依赖失败与取消；`make smoke` 验证真实 MySQL、Redis、RabbitMQ 依赖和多副本就绪状态。worker 负责 outbox 投递与消费，scheduler 负责登记到期计划。

## 管理员认证与领域命令

system 领域拥有管理员、会话、refresh token 摘要三张表。`make migrate` 显式运行 goose SQL 迁移；`make bootstrap` 幂等创建初始管理员。进程启动不执行 AutoMigrate。生命周期、配置和命令见 [管理员认证](../../docs/authentication.md) 、[角色授权](../../docs/authorization.md)与[操作日志](../../docs/operation-audit.md)。

## 字典、配置与导航

字典管理和普通业务配置已接入，支持独立读写权限、版本冲突与事务审计。使用与接口边界见[字典与系统配置](../../docs/system-settings.md)。后台侧栏按分组展开/收起，标签支持右键菜单、键盘 Shift+F10 和右上角操作入口。

文件上传、任务中心和定时清理见[文件与任务](../../docs/files-and-tasks.md)。
