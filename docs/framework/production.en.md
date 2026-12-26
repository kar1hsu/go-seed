# Production configuration

[简体中文](production.md) · **English**

This guide covers the processes in the Full edition. Its development Compose project defaults to `goseed`, with the gateway on port `8088`. Before a release, plan how to back up the databases and private storage, which images to keep for rollback, and how to distribute certificates and keys. See the [deployment guide](deployment.en.md) for edition isolation and migration order.

## Ingress and RPC

Set `ENV_MODE=pro` for production processes. The local `.env` file and Compose default to `dev`. In production, go-zero uses its production load-shedding settings and system-rpc leaves reflection disabled. Public health endpoints expose only liveness and readiness. Business RPC methods still check the service credentials and user identity on every call.

In production, the two APIs require `ADMIN_COOKIE_SECURE=true` and `MEMBER_COOKIE_SECURE=true` respectively at startup. Specify complete HTTPS origins in the allowlists. Terminate TLS at a trusted HTTPS gateway and keep the gateway-to-API connection on a controlled network. Avoid trusting an entire private subnet by default. Limit `TRUSTED_PROXY_CIDRS` to the IP addresses or CIDR ranges of the actual proxies directly in front of the API. The parser walks the forwarded address chain from right to left, skipping trusted hops and stopping at the first untrusted address.

Configure RPC certificates with these variables.

| Variable | Purpose |
| --- | --- |
| `RPC_TLS_CA` | Path to the PEM CA file trusted by the APIs, member-rpc, and the RPC probe |
| `SYSTEM_RPC_TLS_NAME` / `MEMBER_RPC_TLS_NAME` | Service hostname in the certificate's subject alternative names (SANs) |
| `SYSTEM_RPC_TLS_CERT` / `SYSTEM_RPC_TLS_KEY` | Paths to the system-rpc server's PEM certificate chain and private key |
| `MEMBER_RPC_TLS_CERT` / `MEMBER_RPC_TLS_KEY` | Paths to the member-rpc server's PEM certificate chain and private key |

The minimum TLS version is 1.2. Clients verify the issuing CA and hostname. Verification is mandatory, and production rejects plaintext RPC. TLS protects transport. The service credential allowlist controls which callers are authorized. Have the deployment system issue and rotate certificates and mount them read-only. The reference Compose configuration passes through the settings and leaves certificates, HTTPS domains, and production secrets to the deployment. Use a separate Compose override or your orchestrator to mount files at the configured paths. APIs need only the CA. Mount each RPC service's own certificate and private key. The production RPC probe uses the same CA and the matching service name.

The following example uses paths inside the containers. The deployment system supplies the certificates.

```dotenv
ENV_MODE=pro
ADMIN_COOKIE_SECURE=true
MEMBER_COOKIE_SECURE=true
ADMIN_ALLOWED_ORIGINS=https://admin.example.com
MEMBER_ALLOWED_ORIGINS=https://app.example.com
RPC_TLS_CA=/run/secrets/rpc-ca.pem
SYSTEM_RPC_TLS_NAME=system-rpc
MEMBER_RPC_TLS_NAME=member-rpc
SYSTEM_RPC_TLS_CERT=/run/secrets/system.crt
SYSTEM_RPC_TLS_KEY=/run/secrets/system.key
MEMBER_RPC_TLS_CERT=/run/secrets/member.crt
MEMBER_RPC_TLS_KEY=/run/secrets/member.key
```

The Compose gateway uses a dedicated ingress network. `INGRESS_PREFIX` sets the first three octets of a private IPv4 address, defaulting to `172.30.86` in this edition. The subnet is `.0/28`, the dynamic pool is `.8/29`, and the gateway has the fixed address `.2`. The APIs trust only that address as a `/32`. If the network overlaps an existing one, choose an unused prefix and recreate the project network during a maintenance window. The gateway and databases are on separate networks. Development API ports bind only to loopback.

`admin-web` joins only a separate internal network, mounts frontend releases read-only, and publishes no host port. See [frontend publishing and rollback](deployment.en.md#publish-the-admin-panel-independently) and the [production rollout](deployment.en.md#production-rollout).

The reference Nginx configuration sets CSP, nosniff, Referrer-Policy, and headers that prevent framing. Element Plus generates styles at runtime and needs `style-src 'unsafe-inline'`. Scripts remain restricted to the same origin. Set `Strict-Transport-Security` only at the real HTTPS ingress, for example with `max-age=31536000`. The local HTTP example omits HSTS. With multiple proxies, overwrite untrusted forwarding headers at the edge and specify which proxies each hop trusts.

Replace the local `admin / admin123` and `root / root` credentials in production and assign a distinct `APP_NAMESPACE`. Configure `ADMIN_BOOTSTRAP_PASSWORD`, `MYSQL_ROOT_PASSWORD`, and [`REDIS_PASSWORD`](deployment.en.md#redis-password) first. The initial `make init` generates random credentials for the two MySQL application accounts, RabbitMQ, authentication, and RPC. It preserves an existing `.env` and leaves active database passwords unchanged. The worker needs no administrator JWT keys. Use separate passwords and service keys, least-privilege database access, restricted access to Redis, and private object storage.

## Data and migrations

Run pending [system](../../services/system/migrations/) and [member](../../services/member/migrations/) migrations in that order from a deployment job using this edition's new images. Dictionary references require system migration `00012`. Migration `00013` initializes member limits and audit retention, and `00019` moves them under general settings permissions. Scheduling and recovery also depend on `00010` and `00011`. Menu tables and role grants require `00014` through `00017`. Follow the [upgrade guide](deployment.en.md#upgrade-an-existing-installation) to stop writes from the old release and verify data. Grant permissions explicitly to ordinary roles. The migration process uses a dedicated connection without the usual 2-second read timeout. A 10-minute command context bounds DDL. Migrations never automatically roll back or truncate audit history. Run SQL Down migrations only when the data fits the previous column widths. Check for audit names of 64 characters or more before a production rollback.

The [system setting](system-settings.en.md#default-settings) `audit_retention_days` defaults to 0, which keeps all history. Decide on an archive policy before setting a nonzero value. Operators choose the retention period. The release process remains responsible for migrations, deployment, backups, and certificate management.

## Service time zone

All containers and Go processes read `TZ`, which defaults to `Asia/Shanghai`. Deploy an IANA time zone name with the environment configuration. Go services, workers, schedulers, probes, and domain commands validate it at startup and reject empty or invalid values. Leave `time.Local` unchanged while the process runs. The Distroless service images include tzdata, and Go binaries embed IANA data so they also work in minimal environments. Compose passes the same value to Nginx, MySQL, Redis, and RabbitMQ. The pinned MySQL and Redis images include the required time zone data.

Daily grouping, including file directories and export filenames, follows the configured calendar time zone. The MySQL system time zone follows the container. Application and migration connections explicitly set `time_zone=+00:00` to keep MySQL NOW(), timestamp defaults, driver reads and writes, and the UTC API contract consistent. Cron calculates schedules in the configured time zone and stores scheduled times in UTC. After changing time zones, disable and re-enable affected schedules to recalculate their next run. Recreate containers and restart host processes together after changing TZ. Existing object keys and stored timestamps stay unchanged.

## Identity keys

Use unpadded base64url for every key. Ed25519 public keys are 32 bytes. Private keys are 64 bytes in Go's seed-plus-public-key format. Each refresh recovery HMAC key is a separate 32-byte value. Startup rejects invalid lengths, invalid encodings, mismatched key pairs, and attempts to use a public key or private key seed as the refresh key.

| Process | JWT configuration | Refresh recovery |
| --- | --- | --- |
| system-rpc | `ADMIN_TOKEN_PRIVATE_KEY`, `ADMIN_TOKEN_PUBLIC_KEY` | `ADMIN_REFRESH_KEY` |
| admin-api | `ADMIN_TOKEN_PUBLIC_KEY` | None |
| member-rpc | `MEMBER_TOKEN_PRIVATE_KEY`, `MEMBER_TOKEN_PUBLIC_KEY` | `MEMBER_REFRESH_KEY` |
| app-api | `MEMBER_TOKEN_PUBLIC_KEY` | None |
| worker, scheduler, domain management commands, admin Vite server, Nginx | None | None |

`make init` generates missing key sets for the two identity domains, validates existing values, and preserves them. If only a public key remains, initialization cannot silently replace its private key. It also rejects shared JWT keys or refresh keys across domains and any refresh key that matches either domain's public key or private key seed. Keep these values independent when injecting them in production. Initialization uses the standard library's `crypto/ed25519` and falls back to a pinned Go build container when Go is unavailable on the host. It exchanges sensitive values through captured stdin and stdout, keeping them out of command-line arguments and initialization logs. It writes `.env` atomically with mode 0600. Legacy `ADMIN_TOKEN_SECRET` and `MEMBER_TOKEN_SECRET` entries can remain in an existing `.env`. Services no longer read them, and the launcher excludes them from local child processes and Compose services.

For local `make dev` runs, the launcher filters each service's environment based on the variables referenced by its YAML. Vite gets only necessary settings such as its port. Compose injects keys per process as listed above. In production, have the deployment system inject secrets and restrict configuration access. Avoid sending the entire `.env` to every container.

Coordinate key changes. Prepare matching keys, update the issuing RPC service and its corresponding API together, then restart them. Each domain supports one active public key, with no multi-`kid` transition or HS256 fallback. Keep `*_REFRESH_KEY` unchanged when rotating only JWT keys. Valid refresh cookies can obtain fresh access tokens. A separate refresh-key rotation affects refresh requests undergoing recovery. Schedule it outside the recovery window or expect those sessions to sign in again.

## Go runtime images

All six Go services use `gcr.io/distroless/static-debian13:nonroot`. The Dockerfile pins the multi-architecture manifest digest and keeps UID/GID 65532. The build uses a pinned Go version with `CGO_ENABLED=0`. Each image carries the process's configuration, server binary, probe, and a data directory with preset permissions. Only system-rpc and member-rpc include their respective management commands. The runtime contains no shell, package manager, or compiler. The gateway and infrastructure use the images declared in the [Compose file](../../deploy/compose/compose.yaml).

The static image supplies trusted CA certificates and tzdata. `TZ` and Go's embedded time zone data remain active. Health checks execute `/app/probe` directly. `make compose-migrate` and `make compose-bootstrap` run the domain binaries without a shell. UID 65532 owns `/app/data/files`, and fresh named volumes inherit its permissions. Grant that UID write access to production bind mounts too.

`make test-runtime` builds each Go image and checks UID/GID, CA roots, file writes and reads, configuration isolation, and executable files with networking isolated, a read-only root filesystem, and a temporary file volume. It tests system-rpc in three time zones. CI runs this check. Use Compose and the smoke commands for complete application integration tests.

Diagnose problems through container logs, the probe, or a separate debug container. Runtime images cannot run `docker exec ... sh/date/ls`. When updating a base image, explicitly update its digest and rerun the container health, migration, authentication, time zone, and file write checks. See the official guides to [image contents](https://github.com/GoogleContainerTools/distroless/blob/main/base/README.md) and [maintained images](https://github.com/GoogleContainerTools/distroless#what-images-are-available).

## Observability in production

With `GRAFANA_ENABLED=false`, reserve host disk space for logs. `make init` creates `logs/` in the project root with a writable directory for each service. Go images still run as UID 65532. Compose adds supplementary host group access using `LOG_GID`. When moving directories or changing the runtime user on Linux, keep read and write access for that group without opening the directory to everyone.

When built-in observability is enabled, Alloy mounts the log tree read-only and keeps its read positions on a separate volume. In production, restrict access to logs, monitor free space, and archive directories left by retired replicas according to your retention policy. For Grafana query permissions, OTLP transport, and tail sampling, see [production observability settings](observability.en.md#production-configuration).

## Messaging and scheduling

The worker uses dedicated RabbitMQ credentials. Enable `RABBITMQ_TLS=true` in production and configure trusted certificates and the appropriate port. The bundled Compose stack uses plaintext RabbitMQ inside the development network. Isolate virtual hosts, users, and queue names by environment. Monitor the oldest unsent outbox entry, jobs still unclaimed 10 minutes after publication confirmation, expired execution leases, unacknowledged messages, dead-letter backlog, scheduler failures, and jobs that exhausted their retries. Publishing and consuming connections reconnect independently. Either connection being down affects readiness. The scheduler uses MySQL and Redis. All replicas must share the same environment settings, time zone, and database. File operations across hosts require shared storage.

Plan application replica counts and infrastructure availability separately. Production needs its own RabbitMQ cluster strategy, Redis failover plan, and database backups. See [files and jobs](files-and-tasks.en.md#upgrades-and-multi-replica-deployments) for migrations and scaling.
