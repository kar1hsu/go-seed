# Files, queues, and scheduled tasks

[简体中文](files-and-tasks.md) · **English**

The Mini edition uses private file storage and an Asynq 0.26.0 queue. The admin-api service streams uploads and downloads. The system-rpc service manages metadata, ownership, permissions, and tasks. The worker consumes tasks and delivers outbox messages. The scheduler runs independently and only enqueues hourly triggers. It has no database connection. The RPC service and worker share domain use cases.

## Admin panel pages

| Page | Available actions |
| --- | --- |
| `/system/files` | Upload, preview, download, and delete your private files |
| `/system/tasks` | Check execution results, request dictionary exports, and retry failed tasks |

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

With `STORAGE_DRIVER=local`, files go under `STORAGE_ROOT`, which defaults to `.data/mini/files` on the host. Compose mounts the `files-data` named volume at the same path in admin-api, system-rpc, and the worker. Independent local directories on separate hosts cannot share files. Use a shared filesystem or S3 for multi-host deployments.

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

A single MySQL transaction commits the task, outbox entry, and audit record for the initiating action. The RPC service can accept a request without accessing the queue, so accepted tasks survive a brief Redis outage.

The worker scans for due outbox entries every second. A successful delivery records only the delivery time. The outbox entry remains until the task finishes. The worker checks and republishes unfinished tasks every 30 seconds to recover from lost queue messages. Messages contain only the task ID and generation. The trace ID, initiator, and result owner all come from the database.

The worker claims a task with a database row lock and holds a two-minute lease. Each execution has a 50-second limit, and the Asynq timeout is one minute. The database tracks up to five execution attempts with exponential backoff. Lost permissions, invalid parameters, and exceeded limits cause immediate failure. If a database failure prevents a status update, Asynq's built-in retries provide a fallback. After the lease expires, the outbox recovers interrupted tasks. The final commit checks the generation and attempt number so stale messages and workers cannot overwrite a newer run's state. Immutable objects, transactional state changes, and idempotent deletions prevent duplicate messages from producing duplicate results. The Asynq TaskID only reduces duplicate scheduling.

The `POST /system/tasks/{id}/retry` endpoint requires `system.task.retry`, accepts only failed tasks, and returns 202. A single transaction resets the attempt count, increments the generation, recreates the outbox entry, and writes an audit entry. Exports still require the original permissions. If cleanup has removed the file from a failed export, the service assigns a new object key.

## Scheduling and lifecycle

Each cleanup run handles expired audit entries according to the [audit log retention period](system-settings.en.md#default-settings). Every 10 seconds, the scheduler attempts to enqueue a cleanup trigger for the current UTC hour. The Asynq TaskID stays the same throughout the hour, and results are retained for 48 hours. The worker uses the schedule type and hour as a unique database key to create a task and its outbox entry before acknowledging the trigger. Restarts and repeated triggers cannot create duplicate tasks.

Deploy one scheduler by default and stop the old instance before an update. Both scheduling and task execution have deduplication safeguards. After a brief queue outage, the scheduler catches up on the current hour. After longer downtime, it skips past hours because cleanup works on current data. The Mini edition offers only the hourly cleanup schedule defined in code. The admin panel lets you review tasks and retry failures. Choose `main` if you need editable schedules and multiple scheduler replicas.

By default, Asynq shares the [Redis password](deployment.en.md#redis-password) used for rate limiting and uses Redis DB 1 with the queue `goseed_mini_dev_tasks`. In custom environments, the queue name derives from the [project name](deployment.en.md#run-both-editions-side-by-side). Use separate names and credentials for each environment. In production, give the queue a dedicated Redis instance with persistence and `noeviction`. Run `make dev` to start six Go processes and Vite. Run `make up` for the complete environment, including the worker and scheduler. Their default health ports are 19301 and 19302 respectively. Compose publishes both only on the loopback interface. Shutdown stops the dispatch loop, stops accepting work, drains in-flight tasks, and then closes connections. Persistent leases allow timed-out work to resume.

## Extending and testing tasks

**Add a task to an existing domain**

1. Define the persistent type code in the [task protocol](../../services/system/internal/task/task.go) and bind its handler in the [domain task registry](../../services/system/internal/application/jobs/registry.go). Tasks that reuse `system.execute.v1` need only a new business task type. The task ID and generation identify and validate the current record.
2. Commit business changes, the task, and the outbox entry in one transaction. Before any external operation, verify permissions and the current attempt. Handle replays using a stable business key. Include only the required identifiers in the message.
3. Use a separate message type for scheduled triggers. Define a stable time slot ID at the [scheduler entry point](../../services/system/jobs/scheduler.go) and register the corresponding handler at the [worker entry point](../../services/system/jobs/worker.go). The worker uses a database unique key to prevent duplicate tasks for the same time slot.

**Integrate a new domain**

- Follow [system/jobs](../../services/system/jobs/) and return a `taskx.WorkerModule` from `services/<domain>/jobs`. Return a `taskx.ScheduleSource` as needed. Give the domain its own versioned message types, delivery ID prefix, and database connection. Modules that only consume messages can omit `Dispatch`.
- Pass the modules to `taskx.NewWorker` and `taskx.NewScheduler` in the [central registry](../../services/internal/jobs/registry.go). Inject configuration and connections only into processes that need them. Preserve each process's readiness checks and resource cleanup. The existing processes can serve the new domain.
- At startup, the registry checks for duplicate names, conflicting message types, and missing handlers. The worker matches the full message type. Unknown messages bypass Asynq retries. Deploy consumers before the producers and schedulers that send new messages.

After [upgrading an existing installation](deployment.en.md#upgrade-an-existing-installation), verify that MySQL, Redis, and file storage are available. You can then update just the task processes as needed. Run only one scheduler in the Mini edition.

```bash
python3 scripts/compose.py up -d --build --no-deps --wait worker scheduler
```

**Verification**

- `make test` covers atomic storage operations, file size boundaries, conditional S3 requests, content validation, CSV formula handling, and existing regression tests.
- `make test-storage` checks concurrent local storage operations and the S3 conditional request protocol. Set `GOSEED_S3_TEST_ENDPOINT/ACCESS/SECRET` for an isolated test service to run live S3 upload, read, conflict, and deletion tests. The suite creates and removes a temporary bucket with a random name. Without those settings, it explicitly skips the live tests. It leaves production buckets untouched.
- `make test-rbac` uses an isolated temporary MySQL database. It tests file ownership, transactional audit rollback, duplicate submissions and deliveries, lease recovery, permission revocation, manual retries, idempotent scheduling, and consumption through a live Asynq queue. The test uses a random queue name and removes only that queue afterward.
- `make rbac-smoke` checks uploads, private downloads, HTTP statuses, exports, worker processing, deletion, and existing admin panel workflows against a running stack.

See the official documentation for [Asynq](https://github.com/hibiken/asynq), the [Asynq API](https://pkg.go.dev/github.com/hibiken/asynq@v0.26.0), and [S3 conditional writes](https://docs.aws.amazon.com/AmazonS3/latest/API/API_PutObject.html).

## Failure recovery

Before enqueueing, the outbox uses a database compare-and-swap operation to assign an increasing delivery sequence number and a 30-second delivery lease. The TaskID is `job-<id>-<generation>-delivery-<delivery>`. If the Redis outcome is unknown or an earlier message has been archived, the next delivery uses a new ID after the lease expires. Database task claims, generations, and leases continue to ensure idempotency. Deliveries do not count toward execution attempts.

If cleanup fails for one object, the worker defers the file for an hour and continues with the rest of the batch. Later batches filter on cleanup_after to prevent repeatedly failing objects from occupying the first 200 slots indefinitely. Schedule messages for a future hour follow the normal retry policy. They are not immediately archived as malformed messages.

Only the download route disables go-zero response buffering. It streams data in 32 KiB chunks. The storage context and HTTP write deadline both allow 60 seconds. Uploads retain their existing timeouts. Nginx disables proxy response buffering. The outermost layer of the admin API finishes handling the upload request body. After rejecting an upload, it discards at most 10 MiB + 1 byte and waits no longer than 5 seconds. This prevents an unread request body from triggering a TCP reset that would cause the gateway to replace a 401 or 403 with a 502.

The worker's Asynq ShutdownTimeout is 8 seconds. The go-zero WaitTime is 20 seconds, and the Compose stop_grace_period is 30 seconds. A process that cannot listen on its health port exits with a nonzero status. Services are configured to restart automatically. The worker holds no JWT signing keys. It executes durable tasks using only current identities and permissions from the database.

S3 uploads use `STORAGE_ROOT/.spool` for temporary storage. At startup and hourly, admin-api removes leftover files older than 24 hours from its own directory. The worker also cleans its own storage directory. When the processes run on different hosts, the worker needs no access to the API's temporary directory.
