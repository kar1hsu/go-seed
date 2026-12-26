# API access logs and trace troubleshooting

[简体中文](observability.md) · **English**

Both APIs write one JSON log entry with the message `http access` for each business request as it enters the HTTP router. Application code, RPC calls, and audit records share the same trace ID. The gateway generates its own `requestId`. Use the `traceparent` header from the upstream response to find the corresponding API request.

| API field | Meaning |
| --- | --- |
| service, method, route | Service name, standard HTTP method, and registered route template. Unmatched routes use unmatched and unknown methods use OTHER. |
| status, duration, bytes | Response status seen by the client, total time, and number of response body bytes actually written. The log level for 5xx responses is error. |
| requestBytes | Positive Content-Length declared by the request. Omitted if absent. |
| businessCode | Application code set by the shared error handler. Requests rejected directly by the framework may lack this field. |
| trace | Trace ID from the server's Traceparent response header. Requests that never reach an application route, such as some 404 and 405 responses, may lack this field. |
| query | Only page, pageSize, enabled, and status. Each value must contain 1–64 ASCII letters, digits, or characters from `_.:-`. |

Before creating a span, the APIs discard incoming traceparent, tracestate, and baggage headers and strip the query string from the request target recorded by the framework. Application handlers still have access to all query parameters. Both APIs hide User-Agent and X-Forwarded-For while go-zero creates HTTP spans, then pass the original headers to application middleware. Trusted proxy checks and rate limiting still use the original address chain. Before sampling, Alloy also removes client address, network peer address, and User-Agent attributes to cover older producers during rolling upgrades. Data already in Tempo expires under the existing retention policy. API access logs exclude raw paths, request and response bodies, headers, cookies, passwords, search terms, client IPs, and user IDs. For file streams, the byte count covers only bytes written. Health probes do not generate API access logs.

Gateway access logs record the normalized URI without the query string, HTTP and upstream status codes, response size, total time at the gateway, and time spent upstream. They omit client IPs, User-Agent, and Referer.

## Host logs

The Mini edition uses `goseed-mini` as the default Compose project and `.env.mini` as the configuration file. Set `ADMIN_WEB_PATH` to change the [default admin panel path](http://127.0.0.1:8188/admin/). To run both editions at once, see [port and data isolation](deployment.en.md#run-both-editions-side-by-side).

Run `make up` to start the stack. With the default `GRAFANA_ENABLED=false`, the gateway and six Go services write logs directly under the repository root. Running `make compose-down` preserves these files.

| Directory | Contents |
| --- | --- |
| `logs/gateway/` | The gateway writes 5xx responses to `error.log` and other requests to `access.log`. It records page requests, so admin-web disables duplicate access logging. |
| `logs/admin-api/`, `logs/app-api/` | API requests, response statuses, and errors |
| `logs/system-rpc/`, `logs/member-rpc/` | Domain RPC and storage failures |
| `logs/worker/<hostname>/`, `logs/scheduler/<hostname>/` | Each container has its own directory so replicas never write to or rotate the same file concurrently. |

Run `make logs` to follow the current `access.log` and `error.log` files. Run it again after recreating task containers. The `make logs-smoke` command sends test requests to running services to check file output, trace correlation, and sensitive field filtering. Use `python3 scripts/compose.py logs` for infrastructure logs such as database logs, process startup failures, and raw Nginx diagnostics.

The gateway and Go services share the file logging settings in `.env.mini`. Existing installations that omit these settings use the defaults below. Recreate the affected containers after changing them.

| Setting | Default | Valid positive integers | Purpose |
| --- | --- | --- | --- |
| `LOG_MAX_SIZE_MB` | 20 | 1–10240 | Per-file rotation threshold in MiB |
| `LOG_MAX_BACKUPS` | 4 | 1–1000 | Backups retained at rotation per replica and log type, excluding the active file |
| `LOG_KEEP_DAYS` | 7 | 1–3650 | Days to retain each backup from its last write |

The gateway checks file sizes once a minute and reopens logs when they reach the threshold. Services remove expired backups at startup and hourly, even when traffic is low. The worker and scheduler also check directories left by stopped replicas. They preserve the directories and any logs that have yet to rotate. These settings leave database audit, Loki, and Tempo retention policies unchanged. By default, `make dev` writes logs to the terminal.

## Diagnose a failed request

1. Copy the 32-character `traceId` from the client's error response and search from the project root.

   ```bash
   trace_id='replace-with-the-trace-id-from-the-response'
   grep -RF "$trace_id" logs/
   ```

2. Check the route, status, application code, and duration in the `http access` entry. Check the upstream status in the gateway entry. For internal RPC failures, `rpc failed` includes `rpcMethod` and `grpcCode`. Expected access denials and cancellations do not generate RPC failure logs. If the RPC service was unreachable, check the caller's failure records because the request never reached the downstream service.
3. For a 503 response with code 100503, follow the same trace to the RPC storage error. For example, `mysqlErrno=1270` and `sqlState=HY000` point to a collation issue without recording the search term. The error entry records only the error type, MySQL error number, and SQLState. It omits driver error messages that could contain business data.

Authorized users can look up values before and after administrator writes in the [audit log](operation-audit.en.md). Audit records and container access logs use separate storage.

## Query logs and traces locally

For persistent use, edit `.env.mini` to set `GRAFANA_ENABLED=true` and run `make up`. To stop the entire observability stack while keeping local logs and observability data volumes, set the flag back to `false` and run the same command. You can also override the setting in the shell for one startup with `GRAFANA_ENABLED=true make up`.

For a temporary session, run the following commands without editing configuration files. The `make observability-up` command starts the application and observability components together. If the Go services run on the host, follow the [host development workflow](#development-on-the-host).

```bash
make observability-up
make observability-smoke
```

In an isolated test environment that allows brief downtime, you can also run `python3 scripts/observability-smoke.py --fault`. It interrupts and restores system-rpc and then does the same for Alloy.

The default Compose environment leaves observability components off. With the profile enabled, both APIs and both RPC services export spans over the internal network to Alloy's OTLP gRPC port. The services sample every trace. Alloy first filters out CheckReady calls for both domains and the standard gRPC health check `grpc.health.v1.Health/Check`. It retains traces with HTTP 5xx responses or gRPC service failures (Unknown, DeadlineExceeded, Internal, Unavailable, DataLoss), as well as traces lasting at least 1 second. For fast authentication failures, permission denials, and rate-limited requests, Alloy uses only `TRACE_BASELINE_PERCENT`, which defaults to 100% and accepts values from 0 to 100. If a trace also includes a service failure, the entire trace remains available. Only file logs are collected from the worker and scheduler. This initial tracing implementation covers HTTP and RPC. Database operations and asynchronous tasks have no separate spans.

| Local endpoint | Default address |
| --- | --- |
| Grafana Explore | http://127.0.0.1:14000/explore |
| Loki HTTP / Tempo HTTP | http://127.0.0.1:14100 / http://127.0.0.1:14200 |
| OTLP gRPC for Go processes on the host | 127.0.0.1:15317 |

Open Grafana Explore. In your local `.env.mini` file, find `GRAFANA_ADMIN_USER` and `GRAFANA_ADMIN_PASSWORD` and use them to sign in. The default username is `admin`. The `make init` command generates a separate random password for Grafana and preserves existing values on subsequent runs.

Grafana reads these two values only when it first creates the administrator account on the data volume. Existing volumes retain the original account. To upgrade an older installation that allowed anonymous access or reset the existing administrator's password to the value in `.env.mini`, run `make observability-up` and then the command below. The default administrator ID is 1. If you renamed the account, set `GRAFANA_ADMIN_USER` to its current username.

```bash
python3 scripts/compose.py exec -T grafana \
  sh -ec 'printf "%s\n" "$GF_SECURITY_ADMIN_PASSWORD" | grafana cli admin reset-admin-password --password-from-stdin'
```

Older deployments may still mount `docker-logs.alloy`. Keep that path in place until you upgrade. The current Compose setup loads only `file-logs.alloy` for log collection. Alloy mounts `logs/` read-only and reads active log files, skipping rotated backups and entries older than 168 hours. It stores read positions on the `alloy-data` volume. Logs from the gateway, APIs, RPC services, worker, and scheduler carry the actual Compose project name. Query them with the `compose_project` and `compose_service` labels. Trace IDs stay in the log lines to keep high-cardinality values out of the index. Loki and Tempo retain data for 168 hours on local named volumes. Shutdown starts with Alloy and Grafana. After receiving the shutdown signal, Tempo allows 35 seconds for query queue cleanup before flushing in-memory traces to disk. Compose allows 90 seconds for the full shutdown.

1. In Grafana Explore, select Loki and use the LogQL below to find the trace ID from the response. For a custom environment, set `compose_project` to the full project name shown at startup. Expand the API log entry and click **View Trace** next to the linked Trace field.
2. In Tempo, expand the API span and its RPC spans to compare timings and statuses. In the span details, click **Related logs** to return to Loki entries for the same time window and trace ID. If the trace is still being batched or awaiting a sampling decision, try again shortly.

```logql
{compose_project="goseed-mini"} |= "replace-with-the-32-character-traceId"
{compose_service="admin-api"} | json | content="http access" | status >= 500
```

When you finish troubleshooting, stop the observability components.

```bash
make observability-down
make smoke
```

The `make observability-down` command first reconfigures running services to stop exporting to the bundled Alloy instance, then stops all four observability containers. Configuration files remain unchanged. The next `make up` still uses `GRAFANA_ENABLED`. Running `make compose-down` removes the containers for all profiles and the project network while preserving named volumes. Running observability components use `unless-stopped` and restart with the application when Docker comes back up. Components you stopped manually stay stopped.

## Development on the host

Set `OTEL_ENDPOINT` for Go processes running on the host. The shell takes precedence over the project's `.env.mini`, followed by `.env.example`. Set an explicit empty value to disable trace export for the current run. When built-in observability is enabled, containers use `alloy:4317`. When it is disabled, containers do not export traces by default. To use a separate collector, set `COMPOSE_OTEL_ENDPOINT` explicitly.

Before running APIs or RPC services on the host, free the application ports used by the full Compose stack. Prepare the tools and migrations as described in [Local development](../../README.en.md#local-development), then run the following commands to keep only infrastructure and observability components in Docker. If you use custom ports, replace the port in the export endpoint with the value of `OTLP_GRPC_PORT`.

```bash
make compose-down
make init
make infra-up
python3 scripts/compose.py --profile observability up -d alloy grafana
OTEL_ENDPOINT=127.0.0.1:15317 make dev
```

The `make test-observability` command uses an isolated temporary Compose project with 0% baseline sampling to verify denials, failures, slow traces, and privacy filtering. It also checks that shutting down the full stack removes the network and preserves named volumes. The normal request correlation check in `observability-smoke` uses the default 100% baseline sampling rate.

## Production configuration

- Local Grafana binds only to the loopback interface and requires sign-in for queries. In production, grant query permissions by role and enable TLS. Direct access to the local Loki and Tempo ports is independent of Grafana authentication. Restrict those ports to the internal network when deploying externally.
- Alloy runs without a Docker socket mount. Allow the collector to read only the designated log directories. Protect host files and observability data volumes separately.
- In go-zero v1.10.2, `otlpgrpc` uses `WithInsecure()`. Keep the current gRPC export traffic on a controlled network on the same host. For cross-host export, use `otlphttp`, enable `OtlpHttpSecure`, and verify certificates.
- In production, reduce Alloy's baseline sampling rate according to traffic and capacity. Keep policies that retain service failures and slow calls. Applications must export every trace so Alloy can decide what to retain after a trace completes. Size the sampling wait time and memory budget to cover the longest requests and export delays you observe.
