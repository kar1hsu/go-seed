# Deployment, upgrades, and data retention

[简体中文](deployment.md) · **English**

If you already have a checkout, run the commands in this guide from its root directory. This edition reads `.env.mini`. For a first installation, see the [quick start](../../README.en.md#quick-start). The [Compose file](../../deploy/compose/compose.yaml) defines the services, and [.env.example](../../.env.example) lists the environment variables.

## Run both editions side by side

| Setting | Full edition | Mini edition |
| --- | --- | --- |
| Release / development branch | `main` / `0.x` | `mini` / `0.x-mini` |
| Compose project / configuration | `goseed` / `.env` | `goseed-mini` / `.env.mini` |
| Gateway / Vite | `8088` / `5173` | `8188` / `5273` |
| Admin API / end-user API | `8081` / `8080` | `8181` / `8180` |
| Host ports for system / member RPC | `19001` / `19002` | `19101` / `19102` |
| MySQL / Redis | `13306` / `16379` | `14306` / `17379` |
| Job infrastructure | RabbitMQ on `15673` and Redis locks for scheduling | Asynq on Redis DB 1 |
| Local worker / scheduler | `19201` / `19202` | `19301` / `19302` |
| Grafana / Loki / Tempo / OTLP | `13000` / `13100` / `13200` / `14317` | `14000` / `14100` / `14200` / `15317` |
| Local file storage root | `.data/files` | `.data/mini/files` |

These are the default host ports. RPC services listen on the host only during `make dev`. Under Compose, the Full edition assigns random loopback ports to worker and scheduler replicas. Mini uses the fixed ports in the table. Both editions serve the admin panel at `/admin/` by default.

Use a separate clone or Git worktree for each deployment. Both editions can share a base name. In each directory, run `make new MODULE=example.com/team/shop` followed by `make up`. To keep the existing Go module, set the base name with `make init PROJECT_NAME=shop` on first initialization.

| First initialization | Full edition | Mini edition |
| --- | --- | --- |
| Framework defaults | `goseed` | `goseed-mini` |
| Last module component is `shop` | `shop` | `shop-mini` |
| Explicit `PROJECT_NAME=shop-dev` | `shop-dev` | `shop-dev-mini` |

### Naming and first startup

- GoSeed derives `PROJECT_NAME` from the last component of the module path, ignoring trailing version components such as `/v2`. An explicit name must be 1–20 characters long, start with a lowercase letter, and contain only lowercase letters, digits, and single hyphens. It cannot end with a hyphen. The names `app`, `mini`, `root`, and `guest` and the suffix `-mini` are reserved. GoSeed adds a short hash when a derived name is reserved or too long. Mini adds the edition suffix automatically.
- Custom deployments choose an available block of host ports in `20000–31999`, skipping any block with a port in use. Each environment file stores the project name, ports, allowed origins, and ingress subnet. Use the URL printed by `make up`. If you change a gateway, Vite, or API port later, check both `ADMIN_ALLOWED_ORIGINS` and `MEMBER_ALLOWED_ORIGINS`. If subnets overlap, change `INGRESS_PREFIX` as described in [ingress networking](production.en.md).
- Compose isolates images, networks, and volumes by project. Each checkout keeps its own `logs/` and frontend releases. Browsers share cookies across ports on a host, so GoSeed separates administrator, member, and Grafana cookies by deployment. By default, a custom installation displays its full project name in the admin panel and hides the framework repository link.
- Custom deployments default to the full project name for `APP_NAMESPACE`. The built-in values are `app` for Full and `app-mini` for Mini. The namespace identifies JWT issuers and audiences, Redis authentication rate limits, and the Full edition's scheduler locks. Keep it consistent across all instances of a deployment. Changing it invalidates existing access tokens.
- Database usernames, database names, and `QUEUE_NAME` use underscores in place of hyphens. For `shop-mini`, the system database is `shop_mini_system`, the member database and its dedicated user are both `shop_mini_member`, and the queue is `shop_mini_dev_tasks`. When sharing external infrastructure, verify the accounts, passwords, and resource permissions for each environment.

### Protect existing installations

`make new` changes the Go module and leaves deployments in place. After initialization, the local environment file is authoritative. Repeating `make init` preserves populated settings. Changing the module or switching Git branches leaves databases and queues in place. For another deployment, use a fresh directory and a new base name. Avoid renaming an existing project in place, copying keys, or sharing volumes.

Project commands select this edition's environment and Compose files and ignore external selectors such as `COMPOSE_PROJECT_NAME`. Before startup, shutdown, or maintenance, they check the containers' working directory and the checkout labels on new volumes and networks. New volumes remain tied to the original directory after `make compose-down`. For older resources without these labels, the commands reuse the existing labels so Compose can keep the resources in place. Preserve the original configuration and checkout path. To move an installation, back up its databases and files and restore them into a separate project. Direct Docker commands bypass these checks.

`.data/mini/deployment.json` tracks three stages. The record starts at `creating` while infrastructure is being prepared, changes to `infra` when infrastructure exists, and reaches `ready` for a complete deployment. It records volume identities and, for a complete deployment, verifies the MySQL instance and both database names. Keep the existing frontend release directory and configuration during upgrades. If a volume is missing or replaced, an infrastructure image version has changed, or the database instance differs, startup stops. Recover the original volumes or follow the [restore procedure](release.en.md#restore-and-roll-back). Never bypass these checks by deleting the record, running `down -v`, or resetting credentials.

After a restore, the `previous` field in the same `.data/mini/deployment.json` records the prior volume set. The switch updates the record atomically. Project commands generate `.data/mini/compose-existing.yaml` as needed to select volumes and reuse existing resource labels. Leave this generated file unchanged.

## Build images

Use BuildKit with support for Dockerfile 1.19 syntax. Both the Go and frontend build stages run on the build host's architecture. Go cross-compiles for `TARGETOS` and `TARGETARCH`. Unchanged dependency manifests allow Docker to reuse the download layer. BuildKit also caches Go build artifacts and the pnpm store.

Compose selects the `task` target for the worker and scheduler. For manual builds, supply `--target task` and either `--build-arg SERVICE_PATH=services/worker` or `--build-arg SERVICE_PATH=services/scheduler`. The task build copies shared packages, domain implementations, and the selected process. Keep new job dependencies in domain packages so the build stays independent of the API and RPC entry points and management commands. API and task images use an HTTP-only probe. RPC images and the host's `bin/probe` support both HTTP and RPC.

## Redis password

When `make init` or `make up` creates `.env.mini`, it generates a random `REDIS_PASSWORD`. Initialization preserves existing passwords. If an existing file has no password entry or an empty value, Redis continues to run without authentication. This also applies if you copied `.env.example` yourself. Enclose passwords containing spaces, `#`, or `$` in single quotes. In production, use a separate random password, restrict network access to Redis, and keep the password out of the admin panel's system settings.

Compose configures [password authentication](https://redis.io/docs/latest/operate/oss_and_stack/management/security/acl/) for the default Redis user. Health checks use [REDISCLI_AUTH](https://redis.io/docs/latest/develop/tools/cli/) automatically. Under Compose, Asynq and the rate limiter use the same Redis instance. The worker and scheduler automatically use the same password. On the host, they share the password only when `QUEUE_HOST` and `QUEUE_PORT` match the Redis endpoint. Set `QUEUE_PASSWORD` separately for a dedicated queue instance.

Once you have upgraded to this version, run `make up` after a password-only change to recreate the affected containers and retain their volumes. Expect a brief interruption while connections switch. Restart host processes and update the server password too if you use external Redis.

## Admin panel path

Set `ADMIN_WEB_PATH=/admin` in `.env.mini`, run `make up`, and open the [admin panel](http://127.0.0.1:8188/admin/). Paths such as `/ops/console` and `/` also work. Segments may contain ASCII letters, digits, underscores, and hyphens. The first segment cannot be `api`, `admin-api`, `healthz`, or `readyz`. Both API paths, cookie paths, and allowed origins stay the same when the panel moves.

For a path-only change, `make up` builds the frontend at the new path and recreates `admin-web`. The gateway and APIs keep running. Refresh your browser at the new URL. Both `make web-publish` and `make web-rollback` require releases with matching paths. If startup checks fail after the switch, the script tries to restore the previous frontend and service path. The configuration still holds the requested path. Fix the issue and retry, or set the previous path and run `make up` again.

## Everyday operations

Define this helper to select the current edition's Compose project. Run the remaining commands in the same terminal.

```bash
seed_compose() {
  python3 scripts/compose.py "$@"
}
seed_compose --profile '*' ps -a
seed_compose --profile '*' volumes
```

| Task | Command and effect |
| --- | --- |
| Read-only checks | `make preflight` checks local requirements. `make status` shows configured URLs, frontend versions, containers, and data state. If MySQL is down, migration checks wait until startup. |
| Check the source and migration targets | `make version`. See Project information (项目信息) in the admin panel for the deployed build. |
| Install, resume, or apply local configuration | `make up` builds missing images and reuses the current frontend if its path has not changed. |
| Apply backend, gateway, or runtime image changes | `make compose-up` rebuilds images and may replace running containers. Publish Vue changes separately. |
| Rebuild services and publish the admin panel | `make rebuild` preserves application data. Follow the upgrade procedure for migrations. |
| Offline backup and recovery | [Stop writes and back up](release.en.md#offline-backups) · [Restore into new volumes and roll back](release.en.md#restore-and-roll-back) |
| Publish Vue changes only | `make web-publish`. Use `make web-rollback` to restore the previous version. |
| Check services and read logs | `make smoke logs-smoke` and `make logs`. For infrastructure, run `seed_compose logs --tail=80 mysql redis`. |
| Stop containers or remove containers and networks | `seed_compose --profile '*' stop` or `make compose-down`. Both keep named volumes, frontend releases, and logs. Resume with `make up`. |

Use `make up` only for local development. It checks project ownership, credentials, ports, and allowed origins, prepares images and infrastructure, verifies migration records in both domains, and starts the application. It automatically migrates and creates the initial administrator only when both databases are empty. On the first run, it signs in through the real gateway, reads the menu, and signs out. Routine startups do not use the initial password. The login hint points to the configuration file without printing the credentials.

- If installation stops partway through, keep `.env.mini`, the data volumes, and `.data/mini/installing`. Retry from the same directory. Startup can resume only if the MySQL instance, database names, and migration list match. A MySQL DDL operation may have partially succeeded. If you see duplicate columns or tables, inspect the schema and migration history before proceeding. Avoid deleting volumes or skipping migration versions manually.
- If another checkout owns the project or original credentials are missing, identify the correct workspace and volumes and restore their configuration. For a port conflict, check `seed_compose ps` and the processes on the host. Update both origin allowlists even if you change only the gateway port.
- For local development, use `make dev`. Host processes and Compose can share a development database within one edition. The host's `STORAGE_ROOT` and the container's `files-data` volume are separate by default. Check file locations before switching.

## Publish the admin panel independently

If the separate gateway and admin-web services are already running under Compose and only `web/admin` changed, run `make web-publish` from the repository root. Once the build, type checks, and entry asset checks pass, the script atomically switches the current and previous release references. It serves `.data/mini/admin-web/live/current` and compares the entry HTML, JavaScript, and CSS byte for byte through the [gateway](http://127.0.0.1:8188/admin/). A failed check restores the original entry point. Run `make web-rollback` to switch back without rebuilding. Publishing identical content again preserves the previous release.

`admin-web` mounts the entire release directory read-only. The `gateway` routes frontend and API requests. Both publish and rollback leave the containers running. Browsers receive uncached HTML. For content-hashed files under `assets/` at the admin path, the server looks in the current release first, then in the previous one. Tabs that span several releases may need a reload. On multiple hosts, distribute one build to every host and make sure all instances can serve both sets of assets before switching the entry point. The local commands update only the current checkout.

If preflight reports modified frontend files, preserve the files for investigation and inspect the current release directory and mount permissions. If the previous release is intact and uses the same path, run `make web-rollback` and repeat `make preflight`. Avoid overwriting a release directory in place. A build cache hit can make both releases point to the same directory.

## Upgrade an existing installation

Before upgrading to the independent task processes, run `make compose-down` on the old version. This removes the project's containers, including stopped `system-worker` and `system-scheduler` containers, and keeps the named volumes. Old processes block startup while running. Even stopped containers block offline backups. If you already switched versions, use `make status` to check project identity and containers first. If old containers remain, return to the previous version and follow the shutdown and backup procedure below.

After switching code, rename the two task port variables in `.env.mini` to `WORKER_PORT` and `SCHEDULER_PORT` without changing their values. Keep exactly one scheduler running in Mini. Preserve the project name, `QUEUE_NAME`, database settings, and storage configuration so existing messages continue to be consumed. New projects use a queue name ending in `_dev_tasks` by default. Check both processes with `make smoke` after startup.

Use `make adopt-infra CONFIRM=goseed-mini` to register existing infrastructure volumes **only** if you previously used `make infra-up` and `make dev` and have never deployed the full application. For a custom project, supply the complete Compose project name. Check the original configuration, containers, and volumes first, and confirm you have backups of the databases and host files. The command writes only a local deployment record. Resume your usual development workflow afterward. If a full deployment is missing its file volume, recover that volume first. Do not use this command to bypass the check.

Schedule a maintenance window for database changes to menu permissions and setting identifiers. If a legacy installation still uses the five-character development password, update `ADMIN_BOOTSTRAP_PASSWORD` in the environment file first. This leaves the existing administrator's password unchanged. Check the current branch, container group, volumes, credentials, and rollback images. Test the target release against the [local acceptance checklist](release.en.md). Pause incoming traffic, wait for requests and jobs to finish, and stop every process that writes with the old version, including host processes. Take an [offline backup](release.en.md#offline-backups) with the original version before upgrading infrastructure images.

```bash
make status
make compose-down
make backup
# Paste the BACKUP=... assignment from the previous step and test the restore in isolation.
make verify-backup BACKUP="$BACKUP"
# Switch versions, check the original project, volumes, and containers, and update the task settings above.
make status
seed_compose build
make infra-start
make compose-migrate
make preflight
make up
make web-publish
make status
```

Mini's system migrations go directly from `00009_menu_layout.sql` to `00012_setting_dictionary.sql`. Keep this gap. The Full edition's schedule and RabbitMQ recovery migrations do not apply to Mini. The settings table gains a nullable dictionary reference. Existing values of all four types stay intact. See the [system migrations](../../services/system/migrations/), [member migrations](../../services/member/migrations/), and [dictionary checks](system-settings.en.md#setup-and-verification).

[00013](../../services/system/migrations/00013_runtime_settings.sql) seeds three [default settings](system-settings.en.md#default-settings) once. Databases that have already applied this migration keep the values set in the admin panel. On older versions, resolve any conflicting application keys before retrying.

[00014](../../services/system/migrations/00014_menus.sql) creates the tables. [00015](../../services/system/migrations/00015_seed_menus.sql) seeds directories, menus, buttons, and dependencies. [00016](../../services/system/migrations/00016_import_menus.go) migrates layout, enabled states, and role grants in one transaction. If validation fails, it keeps the original tables. Investigate and correct the problem before rerunning the migration. [00017](../../services/system/migrations/00017_retire_menu_catalog.sql) removes the retired tables after migration.

[00018](../../services/system/migrations/00018_underscore_codes.sql) replaces dots with underscores in setting keys, dictionary identifiers, and references in a single transaction, preserving values and IDs. Check for collisions within each table before upgrading and resolve conflicting application keys first. Update any external code that uses these identifiers. Historical audit entries keep their original text.

[00019](../../services/system/migrations/00019_setting_permissions.sql) removes the two dedicated buttons for member limits and audit retention and their role bindings. It keeps setting values and general settings permissions. Review role assignments before upgrading because roles with `system.setting.update` can now edit all three settings.

Verify accounts, roles, menus, permissions, and the three settings. Test both allowed and denied actions with a restricted account before reopening traffic. Grant ordinary roles the permissions to create, delete, and manage routes separately. Keep the backend and admin panel on matching versions. For a full rollback, stop writes and restore the matching database backup, service images, and frontend.

## Production rollout

By default, Compose runs one instance of each API, RPC service, and gateway. Rebuilding in place can interrupt service. On a single host without room for parallel deployments, pause writes at the ingress and drain requests before migrating and replacing services. Continuous availability requires a stable, independent ingress and enough capacity to run old and new instances side by side. See [production configuration](production.en.md).

1. **Select the release and rollback point.** Record the commit, image digests, configuration versions, and changes to SQL, permissions, and message formats. Verify that backups can be restored. Rehearse with the same artifacts in isolation and retain the old images and frontend. Rotate keys separately from routine upgrades.
2. **Keep data compatible.** Run migrations from a single release job. Add nullable columns or tables first, deploy code that supports both schemas, then backfill and verify the data. Wait until the rollback window closes to remove columns, old permissions, or legacy message formats. Incompatible changes require a separate rehearsal and a pause in writes.
3. **Deploy providers before callers.** Once the new RPC services and consumers are ready, switch the APIs, job producers, and Vue frontend in that order. Mini runs a single scheduler. Stop the old scheduler before starting its replacement. If the switch crosses an hour boundary, check the cleanup job for the current UTC hour. Test the new instances in isolation. Check `/readyz`, administrator login and menus, member profiles, file downloads, and one traceable job. Use test accounts to protect real users' data.
4. **Shift traffic gradually.** Send a small share of requests to the new release and compare 5xx rates, latency, authentication failures, queue backlog, and retries. If problems appear, stop increasing traffic and return to the compatible older version. Resolve any shared fixed-port or subnet conflicts first. DNS re-resolution alone cannot handle readiness checks and traffic migration.
5. **Drain old instances.** Remove each instance from ingress routing or RPC discovery and confirm it receives no new requests before sending SIGTERM. API and RPC readiness checks start failing at shutdown. Go-zero waits 2 seconds before draining, the process allows up to 70 seconds, and Compose allows 80 seconds. Long-lived connections and large file transfers can still be interrupted. Keep the old resources and logs until acceptance checks pass.
6. **Verify the outcome.** Compare error rates and job results before and after deployment. Sample trace IDs, permissions, member records, and uploaded files. Record the versions actually deployed, migrations, test outcomes, and the rollback decision. Switch to old images only if the database, messages, and credentials remain compatible. Otherwise stop writes first and repair the issue or restore the rehearsed backup.

A client timeout leaves the outcome of a write uncertain. Check application state first. Reuse the original `requestKey` for dictionary exports and the original file ID for upload retries. Never replay a write automatically without a way to make it idempotent. Background jobs use at-least-once delivery, a transactional outbox, leases, and application-level deduplication. See [failure recovery](files-and-tasks.en.md#failure-recovery) and [troubleshooting with logs and traces](observability.en.md#diagnose-a-failed-request).
