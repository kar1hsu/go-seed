# system-scheduler

通过 robfig/cron 每 5 秒扫描 MySQL 到期计划。每个计划时刻竞争独立的 Redis 锁，事务中重新核对启用状态和下次执行时间，登记任务与 outbox 并推进游标。RabbitMQ 投递和执行由 worker 完成。

`make dev` 与 Compose 均启动该进程。单独运行时加载 `services/system/scheduler/etc/system-scheduler.yaml` 所需环境变量，再执行 `bin/system-scheduler -f services/system/scheduler/etc/system-scheduler.yaml`。

`GET /healthz` 检查存活，`GET /readyz` 检查 Redis 和 MySQL 连接。本机进程默认 `http://127.0.0.1:19202/readyz`，Compose 为各副本随机分配回环端口。调度策略、权限、扩容和验证见[文件与任务](../../../docs/files-and-tasks.md)。
