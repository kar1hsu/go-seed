# Files, queues, and scheduled tasks

[简体中文](files-and-tasks.md) · **English**

The Full edition uses private file storage, a transactional outbox in MySQL, and RabbitMQ. The admin-api service streams uploads and downloads. The system-rpc service checks permissions and manages metadata, tasks, and schedules. The scheduler registers tasks as they become due. The worker handles reliable delivery and consumes messages. Domain use cases are shared only within `services/system/internal`.

## Admin panel pages

| Page | Available actions |
| --- | --- |
| `/system/files` | Upload, preview, download, and delete your private files |
| `/system/tasks` | Check execution results, request dictionary exports, and retry failed tasks |
| `/system/schedules` | Manage schedules for registered task types and review recent tasks |

HTTP paths for files and tasks begin with `/admin-api/v1`. Where the examples omit this prefix, the path starts at `/system/`. All write requests require an authenticated administrator and `X-CSRF: 1`. See [Role management](authorization.en.md) for permissions and the [admin API contract](../../apps/admin/api/desc/system/files.api) for complete request definitions.

## Uploading and downloading files

1. Call `POST /admin-api/v1/system/files` with `{ "name": "notes.txt", "size": 5, "contentType": "text/plain" }`. The endpoint returns 201 and `data.record.id`.
2. Upload the raw bytes to `PUT /admin-api/v1/system/files/{id}/content` with content type `application/octet-stream`. Include a Bearer token and `X-CSRF: 1`.
3. The API uses RPC to verify the uploader's current session and permissions, file ownership, and the upload expiration time. It then writes an object that cannot be overwritten. The RPC service reads the object back from storage to verify its size, actual content type, and SHA-256 digest. It marks the file as available and records the upload in the audit log in one atomic operation.
4. After verifying the current session and file ownership, `GET /admin-api/v1/system/files/{id}/content` returns the file as an attachment. A successful response contains raw binary data without a JSON envelope. The response enforces `application/octet-stream`, `nosniff`, and `private, no-store`.
5. The `DELETE /admin-api/v1/system/files/{id}` endpoint returns 202. A single transaction disables downloads, creates the deletion task, and writes the outbox and audit entries. The worker deletes the stored object idempotently.

Each file must be nonempty and no larger than **10 MiB**. Supported formats are PNG, JPEG, PDF, plain text, CSV, JSON, and ZIP. The service also validates JSON syntax. Filenames and audit target names can contain up to 180 characters each. Path separators and control characters are forbidden. If the declared type and actual content differ, the service rejects upload completion. It does not scan for malware.

Upload records remain valid for one hour. After a failure, click “重试上传” (Retry upload) on the original page to reuse the file ID. If the object was written successfully but the completion acknowledgment was lost, the service verifies the existing object and completes the upload without replacing its contents. Selecting a file again after refreshing the page creates a new record. Scheduled cleanup removes incomplete uploads older than 24 hours, files left by failed exports, and temporary upload files. Each run processes up to 200 metadata records.

Files are private to each administrator. Even a super administrator cannot download another administrator's files. The `system.file.read/upload/delete` permissions are separate. Uploading and deleting also require read access. Downloading an export additionally requires the current `system.task.export` permission. Object keys pass only through internal RPC calls and never reach the frontend. Keep the storage directory private and outside the static site.

The file list in the admin panel has a preview dialog. You can view, zoom, and rotate PNG and JPEG images. The panel renders PDFs inline with [PDF.js](https://mozilla.github.io/pdf.js/) pinned to 6.4.299, with controls for page navigation and zoom. TXT, CSV, and JSON previews display up to the first 256 KiB as plain text. A prompt offers the full download for larger files. ZIP files and encrypted or unreadable PDFs prompt you to download the file for local viewing. Previews use the same content endpoint with a Bearer token and never generate public URLs. Closing the dialog, leaving the page, or losing access cancels requests, clears the preview, and releases Blob URLs. The panel escapes text and never executes HTML or scripts. The PDF renderer draws pages with document scripts, forms, and external links disabled. It loads on demand, and the site serves the PDF worker, fonts, and character maps locally without a third-party preview service. The `pnpm dev/build` commands automatically prepare the Git-ignored `public/pdfjs/` assets from pinned dependencies. Closing the preview destroys the PDF document and its worker.

Metadata preserves the original filename for the file list, preview title, and download name. Storage keys follow the **`YYYYMMDD/random-filename`** pattern, for example `20261030/7c8f91b2d3e44a56b7c8d9e0f1a2b3c4`. The server derives the date by converting the record creation time to the shared `TZ` time zone, which defaults to `Asia/Shanghai`. Dates and times in export filenames use the same zone. Database and API timestamps remain in UTC. The server uses `crypto/rand` to generate 16 random bytes and encodes them as a 32-character hexadecimal string, omitting the original name and extension. The same rule applies to uploads and task exports. Local storage automatically creates a single directory for each date, and S3 uses the same object prefix. Uploads with identical filenames get separate records and objects, preserving existing files.

Both new and existing installations must apply migration `00008_file_date_paths.sql` to widen `files.object_key` to `VARCHAR(64)`. Existing flat 32-character keys still work for upload retries, reads, and deletions. Reads use the stored key even after a time zone change, so existing files can stay in place. The migration blocks automatic rollback because narrowing the column could truncate dated paths.

## Storage configuration

With `STORAGE_DRIVER=local`, files go under `STORAGE_ROOT`, which defaults to `.data/files` on the host. Compose mounts the `files-data` named volume at the same path in admin-api, system-rpc, and the worker. Independent local directories on separate hosts cannot share files. Use a shared filesystem or S3 for multi-host deployments.

The `STORAGE_DRIVER=s3` option uses the S3-compatible protocol with the MinIO Go SDK pinned to 7.0.95. Set `S3_ENDPOINT` (host:port without a scheme), `S3_BUCKET`, `S3_ACCESS_KEY`, `S3_SECRET_KEY`, `S3_SECURE`, and `S3_REGION`. Create a private bucket in advance and grant the processes permission to read, write, and delete objects and check the bucket. Keep credentials in the deployment environment only. All three processes must use the same bucket.

For local writes, the service writes to a temporary file, syncs the data, and atomically links the file to the random object key. S3 writes use a single PutObject request with `If-None-Match: *`. Compatible services must support conditional writes. An existing object causes a conflict and remains intact. Transfers use size-limited temporary files on disk. File contents stay out of JSON and protobuf messages, and logs never contain entire files.

## Asynchronous tasks

The [task definitions](../../services/system/internal/task/task.go) include the following task types.

| Type | Purpose |
| --- | --- |
| `system.dictionary_export.v1` | Export dictionaries and their entries to a UTF-8 CSV file with a BOM and add the result to your file list |
| `system.file_delete.v1` | Reliably delete the object and update its metadata status |
| `system.upload_cleanup.v1` | Clean up expired uploads, files left by failed exports, and objects pending deletion |

The task center shows your tasks and system cleanup tasks, including status, attempt count, sanitized error details, timestamps, and trace ID. The details view shows a snapshot taken when you open it. The list refreshes every 5 seconds. Only super administrators can manually retry system tasks.

The `POST /system/tasks/dictionary-export` endpoint accepts a client-generated UUID v4 as `requestKey`. It returns 202 and creates only one task per administrator and key. Retry with the same key after a network failure. Exports require `system.task.export` and read access to dictionaries, files, and tasks. Use a new key for a new export. The admin panel retains the key for a failed request to prevent duplicate tasks.

The service rechecks the account status and permissions before running the export and again before committing the result. It stores no long-lived user token. Signing out leaves authorized tasks in place. Disabling the account or revoking export-related permissions blocks result submission and subsequent downloads. Each export is limited to 1,000 dictionaries, 10,000 entries, and 10 MiB. Exceeding a limit fails the export without silently truncating it. CSV cells are protected against formula prefixes. After a crash, a retry reuses any existing immutable result, preserving the original snapshot.

### Reliable delivery and retries

A single MySQL transaction commits the task, outbox entry, and audit record for the manual action. The RPC service can accept tasks while RabbitMQ is offline. Every second, the worker scans for due outbox entries, publishes routable persistent messages, and waits for publisher confirms. Each `system.execute.v1` message carries only the task ID and generation in its body. The outbox entry is deleted in the transaction that moves the task to a terminal state.

| State | Recovery rules |
| --- | --- |
| Reserved, awaiting publisher confirmation | The delivery lease lasts 30 seconds. After it expires, another replica can publish the message again. |
| Confirmed, awaiting a worker | Wait 10 minutes before republishing to avoid duplicating messages every 30 seconds during a normal backlog. |
| Claimed | Another worker can take over only after the execution lease expires. The lease lasts two minutes by the MySQL UTC clock and renews every 20 seconds. A single execution can take up to 50 seconds. |
| Task execution failed | Recoverable errors use exponential backoff with at most five execution attempts. Lost permissions, invalid parameters, and exceeded limits cause immediate failure. |

The worker maintains separate publishing and consumer connections. Both must be ready for the readiness probe to pass. A publish timeout reopens only the publishing connection. If the consumer connection drops, running tasks can still save results within their execution deadlines. The main queue and `.dead` are durable quorum queues. Consumer concurrency limits the number of unacknowledged messages. The worker acknowledges messages manually after saving results to the database. Messages with an invalid format or version go directly to the dead-letter queue. When a result cannot be saved, the worker uses `x-delivery-count` to wait 1, 2, then 4 seconds before requesting redelivery. On the fourth failure, it sends the message to the dead-letter queue. This limit applies to the individual message. The outbox still recovers unfinished tasks.

Each claim locks the task row in a transaction. The worker checks the generation, attempt number, and validity of the lease before performing external operations and again when writing results. The database rejects writes from workers whose leases have expired. It cannot undo operations already performed in external storage. Task handlers assume at-least-once delivery and handle replays with unique keys, writes that prevent overwrites, and idempotent deletions.

The `POST /system/tasks/{id}/retry` endpoint requires `system.task.retry`, accepts only failed tasks, and returns 202. A single transaction resets the attempt count, increments the generation, recreates the outbox entry, and writes an audit entry. Exports still require the original permissions. If cleanup has removed the file from a failed export, the service assigns a new object key.

## Scheduling and lifecycle

In the admin panel, manage schedules under “系统管理 → 定时任务” (System management → Scheduled tasks) and view execution records in “任务中心” (Task center). The built-in schedule runs at the start of each hour by default. You can reschedule or disable it, but you cannot delete it. You can delete custom schedules after disabling them. Tasks already submitted still run. Each task snapshot keeps the original schedule name, trigger method, and scheduled time. Schedules are registered separately even if they share a task type.

| Endpoint under `/admin-api/v1/system` | Permission | Behavior |
| --- | --- | --- |
| `GET /schedules` | `system.schedule.read` | Filter by name, type code, and status. The response includes registered types and the scheduling time zone. |
| `POST /schedules` | `system.schedule.create` | Create a schedule with a unique name and a registered task type. |
| `PUT /schedules/{id}` | `system.schedule.update` | Edit the name, cron expression, enabled status, and catch-up policy. The task type is fixed. |
| `DELETE /schedules/{id}?revision=…` | `system.schedule.delete` | Delete a disabled custom schedule. |
| `POST /schedules/{id}/run` | `system.schedule.run` | Run an enabled schedule manually and return 202. Repeated submissions by the same administrator for the same schedule and UUID v4 `requestKey` create only one task. |

Updates, deletions, and manual runs check `revision` and return 409 for a stale version. Manual actions and their audit records commit together. Manual runs leave the next scheduled time unchanged. Automatic triggers leave the edit revision unchanged. Viewing task details also requires `system.task.read`.

- Use robfig/cron's five fields in order (minute, hour, day of month, month, day of week). For example, `0 2 * * *` runs daily at 02:00 in the service time zone. The scheduler rejects a seconds field, `@every`, and per-schedule time zones. Only registered tasks that require no user parameters are eligible. The current task, `system.upload_cleanup.v1`, removes expired files and enforces the [audit log retention policy](system-settings.en.md#default-settings). Dictionary exports and file deletions still start through their respective application endpoints.
- Every scheduler scans immediately on startup and every 5 seconds thereafter. Each scan uses the database's UTC clock and reads up to 100 due records. Replicas compete for a Redis lock keyed by project, environment, domain, database, schedule ID, and scheduled time. The lease lasts 10 seconds, and the scan times out after 4 seconds. After acquiring the lock, the scheduler rereads the schedule with `FOR UPDATE`, checks its enabled status and cursor, and writes the unique task, outbox entry, latest task ID, and next run time in one transaction. An expired holder cannot release a newer lock. If Redis is unavailable, the scheduler never proceeds without the lock.
- Registration errors such as an unsupported schedule type or invalid cron expression preserve the original scheduled time. The scheduler records `lastError` and `retryAfter` and retries after one minute. Schedules in backoff do not count toward the scan limit. The admin panel displays the reason and retry time. Saving changes, disabling the schedule, or successfully advancing the cursor clears the error. A stale replica cannot overwrite newer edits.
- The `once` policy combines missed minutes into a single catch-up run. The `skip` policy skips them. If a run is also due in the minute when the scheduler recovers, it runs once for that minute. When you re-enable or reschedule a task, execution resumes at the newly calculated next run time. All processes share `TZ`, while the database and API use UTC. Each scheduled time is registered only once per schedule, but handlers must tolerate duplicate delivery. Tasks from different schedules, different run times, or manual triggers can run concurrently.

## Upgrades and multi-replica deployments

When switching from Asynq to RabbitMQ, stop the old scheduler and worker first. Follow the [deployment guide](deployment.en.md#upgrade-an-existing-installation) to migrate and check role permissions. Unfinished durable tasks recover from `task_outbox`. The built-in hourly schedule keeps its original deduplication key. The old Redis queue has no active consumer, so you can leave Redis intact.

Task replicas in one environment must share MySQL, Redis, the queue name, virtual host, time zone, and object storage. Set both replica counts in `.env`. Each defaults to 1. This example starts two replicas of each process.

```dotenv
WORKER_REPLICAS=2
SCHEDULER_REPLICAS=2
```

Run `make up` to apply the replica counts and `GRAFANA_ENABLED` setting. A temporary `make observability-up` session reads the same replica counts. A `--scale` override applies to that command only. Run `make smoke` to check replica counts and the health of each replica.

After [upgrading an existing installation](deployment.en.md#upgrade-an-existing-installation), verify that MySQL, Redis, RabbitMQ, and file storage are available. You can then update just the task processes as needed.

```bash
python3 scripts/compose.py up -d --build --no-deps --wait worker scheduler
```

With `make dev`, the worker and scheduler run on the host and listen on ports 19201 and 19202 respectively by default. Compose assigns loopback ports automatically, and `make smoke` discovers each replica. The development stack runs a single node each for RabbitMQ, Redis, and MySQL. Plan separate high-availability deployments, storage, and backups for production. Configure `RABBITMQ_HOST`, `RABBITMQ_PORT`, `RABBITMQ_USER`, `RABBITMQ_PASSWORD`, `RABBITMQ_VHOST`, `RABBITMQ_TLS`, and `QUEUE_NAME`. The default project uses `goseed_dev_tasks`. Custom queue names derive from the [project name](deployment.en.md#run-both-editions-side-by-side). Use separate credentials and queue names for each environment. The internal addresses and plaintext ports in Compose apply only to the bundled development services.

For more procedures, see [Upgrading an existing installation](deployment.en.md#upgrade-an-existing-installation) and [Diagnosing a failed request](observability.en.md#diagnose-a-failed-request).

## Extending and testing tasks

**Add a task to an existing domain**

1. Define the persistent type code in the [task protocol](../../services/system/internal/task/task.go) and bind its handler in the [domain task registry](../../services/system/internal/application/jobs/registry.go). Tasks that reuse `system.execute.v1` need only a new business task type. The task ID and generation identify and validate the current record.
2. Commit business changes, the task, and the outbox entry in one transaction. Before any external operation, verify permissions and the current attempt. Handle replays using a stable business key. Include only the required identifiers in the message.
3. Only tasks that require neither a user identity nor input parameters can set `scheduleName`. The admin panel options, schedule saves, manual runs, and scans for due schedules use the same declaration. Dictionary exports and file deletions must start through their existing application endpoints.

**Integrate a new domain**

- Follow [system/jobs](../../services/system/jobs/) and return a `taskx.WorkerModule` from `services/<domain>/jobs`. Return a `taskx.ScheduleSource` as needed. Give the domain its own versioned message types, delivery ID prefix, and database connection. Modules that only consume messages can omit `Dispatch`.
- Pass the modules to `taskx.NewWorker` and `taskx.NewScheduler` in the [central registry](../../services/internal/jobs/registry.go). Inject configuration and connections only into processes that need them. Preserve each process's readiness checks and resource cleanup. The existing processes can serve the new domain.
- At startup, the registry checks for duplicate names, conflicting message types, and missing handlers. The worker matches the full message type. Unknown message types go to the dead-letter queue. Deploy consumers before the producers and schedulers that send new messages.

**Verification**

- `make test` covers atomic storage operations, file size boundaries, conditional S3 requests, content validation, CSV formula handling, and existing regression tests.
- `make test-storage` checks concurrent local storage operations and the S3 conditional request protocol. Set `GOSEED_S3_TEST_ENDPOINT/ACCESS/SECRET` for an isolated test service to run live S3 upload, read, conflict, and deletion tests. The suite creates and removes a temporary bucket with a random name. Without those settings, it explicitly skips the live tests. It leaves production buckets untouched.
- `make test-rbac` uses an isolated temporary MySQL database. It tests file ownership, transactional audit rollback, duplicate submissions and deliveries, lease renewal for slow tasks, takeover after lease expiration, concurrent file deletions, partial failures, schedule backoff, republishing after confirmation, permission revocation, manual retries, scheduling contention across replicas, and takeover after a Redis lock expires. It also tests confirmations, redelivery, dead lettering, reconnection, and shutdown with a live RabbitMQ instance. The test uses a unique queue name and removes only its own queue and dead-letter queue afterward.
- `make test-task-recovery` builds two workers and two schedulers in an isolated Compose project with a random name, temporary credentials, a dedicated network and volumes, and no published host ports. After repeated deployments, it stops and restarts RabbitMQ and Redis separately, forcibly terminates a worker during cleanup, and waits for the actual lease to expire. It checks execution counts, 100 real files, their metadata, and the outbox. It removes the test project's containers, volumes, and application images when finished.
- `make rbac-smoke` checks uploads, private downloads, HTTP statuses, exports, worker processing, deletion, schedule management, conflict handling, and permissions against a running stack.

See the official documentation for [RabbitMQ acknowledgments and confirms](https://www.rabbitmq.com/docs/confirms), [quorum queue redelivery counts](https://www.rabbitmq.com/docs/quorum-queues#poison-message-handling), [robfig/cron](https://pkg.go.dev/github.com/robfig/cron/v3), [Redis distributed locks](https://redis.io/docs/latest/develop/clients/patterns/distributed-locks/), and [S3 conditional writes](https://docs.aws.amazon.com/AmazonS3/latest/API/API_PutObject.html).

## Failure recovery

Publishers compete for an outbox delivery version using conditional database updates. The MessageId is `job-<id>-<generation>-delivery-<delivery>`. Claiming a task for execution also increments the version, so a late publisher confirmation cannot overwrite a subsequent task retry. Sequence numbers can have gaps. Duplicate deliveries do not count toward execution attempts.

Manual deletions and scheduled cleanup share the same file claim logic. Cleanup skips any file with an explicit deletion task pending or in progress. Each file lease belongs to a specific execution batch. Storage operations run outside the transaction. If deleting an object fails, the worker continues with the rest of the batch and defers the failed file for one hour. The cleanup run is marked as failed and shows the reason. Even an immediate manual retry cannot report success simply because the failed file is still in backoff.

Only the download route disables go-zero response buffering. It streams data in 32 KiB chunks. The storage context and HTTP write deadline both allow 60 seconds. Uploads retain their existing timeouts. Nginx disables proxy response buffering. The outermost layer of the admin API finishes handling the upload request body. After rejecting an upload, it discards at most 10 MiB + 1 byte and waits no longer than 5 seconds. This prevents an unread request body from triggering a TCP reset that would cause the gateway to replace a 401 or 403 with a 502.

After receiving a shutdown signal, the worker gives in-flight tasks an 8-second grace period. The go-zero WaitTime is 20 seconds, and the Compose stop_grace_period is 30 seconds. A process that cannot listen on its health port exits with a nonzero status. Services are configured to restart automatically. The worker holds no JWT signing keys. It executes durable tasks using only current identities and permissions from the database.

S3 uploads use `STORAGE_ROOT/.spool` for temporary storage. At startup and hourly, admin-api removes leftover files older than 24 hours from its own directory. The worker also cleans its own storage directory. When the processes run on different hosts, the worker needs no access to the API's temporary directory.
