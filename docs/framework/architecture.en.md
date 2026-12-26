# System architecture

[简体中文](architecture.md) · **English**

Six Go processes share a single [Go module](../../go.mod). The HTTP layer handles the wire protocol. Each domain owns its business rules, data, and transactions. See the [directory layout](directory-structure.en.md) for where the code lives.

## System overview

```mermaid
flowchart TB
  Admin[Browser] --> Edge[gateway]
  App[Member client] --> Edge
  Edge -->|Pages and static assets| Web[admin-web]
  Edge -->|/admin-api/| AdminAPI[admin-api]
  Edge -->|/api/| AppAPI[app-api]
  AdminAPI --> System[system-rpc]
  AdminAPI --> Member[member-rpc]
  AppAPI --> Member
  AppAPI -->|Ping and readiness checks| System
  Member -->|Authorization, member limits, and readiness checks| System
  Member --> MemberDB[(member database)]
  Member --> Cache[(Redis)]
  System --> Cache
  System --> SystemDB[(system database)]
  AdminAPI -->|Stream files| Store[Private file storage]
  System -->|Verify objects| Store
  Worker[worker] --> Store
  Worker -->|Claim tasks and outbox entries| SystemDB
  Scheduler[scheduler] -->|Scheduling locks| Cache
  Scheduler -->|Schedule cursors and task registration| SystemDB
  Worker -->|Publisher confirms| Queue[(RabbitMQ)]
  Queue -->|Task messages| Worker
```

The [gateway](../../deploy/nginx/default.conf) handles all same-origin requests. The admin panel defaults to `/admin/`. Set `ADMIN_WEB_PATH` to change the mount path. On a separate internal network, [admin-web](../../deploy/nginx/admin-web.conf) serves pages and static assets. You can [deploy Vue updates independently](deployment.en.md#publish-the-admin-panel-independently). Both APIs connect to RPC services by address. The default Compose setup uses Docker DNS for container discovery and requires no etcd cluster.

On each API, `/healthz` checks the process and `/readyz` checks downstream dependencies. The readiness endpoint starts returning 503 before the process shuts down. The system service checks that the administrator account has been initialized. The member service checks the member table and verifies that it can read member limits. Ping checks RPC connectivity. The startup process separately verifies the full set of migration versions.

## Service boundaries

| Process | Responsibilities | Dependencies |
| --- | --- | --- |
| gateway | Route same-origin requests, set response headers, and log access | admin-web, admin-api, app-api |
| admin-web | Serve Vue pages and static assets and provide a fallback for client-side routes | Read-only mount of the frontend release directory |
| [admin-api](../../apps/admin/api/README.md) | Handle administrator access, session cookies, admin panel endpoints, and authorized file transfers | system and member RPC services, file storage |
| [app-api](../../apps/app/api/README.md) | Handle member registration, sign-in, profiles, sessions, and basic health checks | member RPC service, system health checks |
| [system-rpc](../../services/system/README.md#rpc-调用范围) | Manage administrators, policies, menus, audit logs, dictionaries, settings, files, and tasks | system database, Redis, storage |
| [member-rpc](../../services/member/README.md#rpc-调用范围) | Manage member identities, sessions, administrative operations, and change events in the member domain | member database, Redis, system RPCs for authorization and limits |
| [worker](../../services/worker/main.go) | Scan the outbox, consume tasks, and run exports, deletions, and cleanup | system database, RabbitMQ, storage |
| [scheduler](../../services/scheduler/main.go) | Register tasks when five-field cron schedules are due | system database, Redis locks |

Before adding a service, define data ownership and the data lifecycle. See the [guide to adding a module](new-module-guide.en.md).

## Code layers

Synchronous requests and asynchronous processing share business rules at the domain use case layer. The scheduler triggers due tasks and the worker runs them. The [central registry](../../services/internal/jobs/registry.go) supplies schedule sources to the scheduler and message handlers to the worker.

```text
HTTP handler → API logic → RPC client → RPC server → RPC logic ─┐
                                                                ├→ application → repository → MySQL
worker → services/internal/jobs → services/<domain>/jobs ───────┘
```

- **handler/server** handles protocol input and output and preserves the generated code structure.
- **API logic** converts DTOs, combines a limited number of API results, and maps errors. It never runs database transactions.
- **RPC logic** calls the application layer and converts protocol types. Keep reusable domain rules in the application layer.
- **application** implements the rules, authorization, transactions, and task coordination for a use case. Both RPC services and the worker call it.
- **repository/model** handles queries, persistence, and GORM mappings within a single domain.
- **ServiceContext** wires dependencies for each process. Create resources as needed and inject them through constructors. Avoid mutable singletons such as `app.DB` or a global Enforcer.

Implement simple CRUD operations directly as application methods. Skip domain, manager, or service layers that would only forward calls. Define repository interfaces around actual callers' needs. Individual tables do not require generic Repository interfaces.

## Identity and data boundaries

- The system service issues tokens for [administrator authentication](authentication.en.md), and the member service issues tokens for [member authentication](member-module.en.md#identity-and-sessions). After verifying the signature, the API calls the RPC service with its service credentials and the original token. The RPC service verifies the account, session, and version against the primary database and makes the final authorization decision for the use case.
- The system service uses a [Casbin snapshot](authorization.en.md#consistency-and-revocation) for the current policy version. Administrative use cases in the member domain call the system service's `CheckAccess` before checking member data. Hiding a menu item affects navigation only.
- Each domain has its own MySQL database, database account, and goose migrations. Pass only business IDs across domains. Do not create cross-database foreign keys or run cross-domain joins. APIs and RPC services combine data through public contracts. Each GORM transaction covers writes within a single domain.
- [Dictionaries and settings](system-settings.en.md) store general business parameters, member limits, and the audit log retention period in days. Processes read credentials, ports, time zones, and logging options from the environment. Redis provides rate limiting and scheduling locks. Database unique keys and transactions enforce task deduplication.

## Asynchronous tasks and auditing

You can build, start, and deploy the [scheduler](../../services/scheduler/main.go) and [worker](../../services/worker/main.go) independently. The [central registry](../../services/internal/jobs/registry.go) assembles the domain modules for each process. The scheduler initiates tasks and the worker executes them. The system domain owns the associated tables and business transactions. Other domains integrate through their own `jobs` entry points.

1. A local transaction in the system database records durable tasks, such as file deletions and dictionary exports, together with their `task_outbox` entries. The worker scans for due entries and publishes `system.execute.v1` messages containing only the task ID and generation.
2. The worker loads the initiator and task from the database, checks permissions and status for that task type, and acquires an execution lease. Handlers assume at-least-once delivery and handle duplicates with unique keys, conditional updates, object writes that prevent overwrites, and idempotent deletions.
3. The scheduler scans for due schedules and uses robfig/cron to compute the next run time. After acquiring a Redis lock, it rechecks the schedule, creates the task and outbox entry, and advances the cursor in a single transaction. The worker handles both publishing to and consuming from RabbitMQ.
4. The task center shows execution records and lets authorized administrators retry failed tasks. See [Files and tasks](files-and-tasks.en.md) for details on leases, delivery, and recovery.

[Audit log entries](operation-audit.en.md) commit in the same transaction as their corresponding system changes. The member domain writes events to a local table that the member details page reads. Each domain manages its own audit trail. Use access logs to troubleshoot request traces.

## Files and deployment

After authorization, `admin-api` streams files directly to and from private storage. The `system-rpc` service verifies objects and their ownership, and the `worker` handles exports and cleanup. All three processes must have access to the same volume or S3 bucket. Only metadata travels over RPC.

[Compose](deployment.en.md) exposes the admin panel and HTTP APIs through the gateway. RPC traffic stays on the internal network. [Production deployments](production.en.md) require HTTPS and RPC over TLS with certificate verification. [Logs and traces](observability.en.md) explains how to use a trace ID to correlate API, RPC, and database failures.
