# Local acceptance tests and data recovery

[简体中文](release.md) · **English**

## Release checklist

Run these steps separately in each edition's checkout. For a basic installation, you only need the tools listed in the [quick start](../../README.en.md#quick-start). Acceptance testing also requires [Go, Node.js, and pnpm](../../tools/versions.env), npm, a C compiler for Go's race detector, access to a local Docker Unix socket, and enough disk space for the containers. The initial installation needs internet access.

```bash
make tools
pnpm --dir web/admin install --frozen-lockfile
make browser-tools
make acceptance
```

`make browser-tools` installs the pinned Playwright version and headless Chromium in `.tools/browser/`. `make acceptance` runs the following steps in order and stops at the first failure.

| Step | What it checks |
| --- | --- |
| `make version` | Admin package version, source revision, and target migrations for system and member. In production builds, check the source revision and build time under Project information (项目信息) in the admin panel. Local frontend changes add `-dirty` to the revision. Builds without Git metadata show `local`. |
| `make check test build` | Documentation links, module boundaries, reproducible code generation, static checks, unit tests, and builds of the services and frontend. |
| Browser tests | Tests the newly built `dist` with local mock APIs. Covers login, permissions, menu ordering, filters, table preferences, dialogs, tabs, and narrow screens. Running `make test-ui` separately rebuilds the frontend first. |
| Isolated deployment and recovery | Copies source files into a temporary directory and uses a random project name, separate ports, and dedicated volumes. Checks first login and repeated startup through the real gateway, default Redis authentication, data retention with empty and custom Redis passwords, gateway log rotation, expiry and continued writes, frontend publishing and rollback, rejection of migration mismatches, recovery from a failed path change, rebuilds with existing data, offline restore, and switching back to the prior data set. Cleanup uses project and ownership labels to remove only the test resources. |

Run `make test-deployment` for deployment and recovery alone. During frontend publication and rollback, the test checks the gateway and `admin-web` container IDs and start times. It requests a script unique to the previous release to make sure older tabs can still load their assets. After rebuilding, restoring, and switching back, it compares test data in both application databases, Redis, queue storage, and files.

Full acceptance also signs in to the temporary project's real admin panel in Chromium. It checks menus, list endpoints, and table settings page by page, then signs out. It runs `test-auth`, `test-rbac`, `test-member`, and their HTTP checks against the same temporary containers. These tests cover sessions, role grants, uploads, export jobs, and members with Go race detection enabled. Password tests can take several minutes with the race detector.

Acceptance testing leaves Git history, tags, and remote releases untouched. Before publishing, record the commit, image digests, migration versions, and test results. Run the [external dependency checks](development-guide.en.md#verification-requirements) relevant to your changes, including object storage, queues, or observability. Rehearse the [production rollout](deployment.en.md#production-rollout) separately.

## Offline backups

This procedure applies only to a complete development-mode Compose deployment with local storage. Pause incoming traffic, wait for active requests and jobs to finish, and stop host processes that can write data, including `make dev`. Keep the original checkout and configuration.

```bash
make status
make compose-down
make backup
```

`make compose-down` keeps named volumes. Running only `stop` leaves containers attached to the volumes, which blocks the backup. When the backup finishes, paste the last line printed by the command, `BACKUP=...`, into the current terminal to set the `BACKUP` variable below. The Full edition stores backups in `.data/backups/` and Mini uses `.data/mini/backups/`.

```bash
make verify-backup BACKUP="$BACKUP"
make up
```

- Backups include `settings.env`, both MySQL application databases, Redis, and the container volume for uploads. Full also includes RabbitMQ data. Mini stores Asynq data in Redis. The `manifest.json` file records the project, edition, infrastructure images, MySQL identity, and file checksums.
- **Backups contain plaintext passwords and private keys.** Limit access to the current user. Keep an encrypted copy on a separate host along with the corresponding code and images. Restore only from trusted sources. The `verify-backup` command checks files, permissions, SHA-256 checksums, and archive structure offline. Test an actual restore in isolation as well.
- Back up the host's `STORAGE_ROOT`, external object storage, logs, observability data, and frontend releases separately. For S3 deployments, coordinate database and object storage backups.

## Planned changes to data configuration

A complete deployment records the database accounts, credentials, queue settings, namespace, token keys, and storage type. If startup, preflight, or maintenance reports a mismatch with the active volumes, check the project and data generation shown by `make status` and recover the corresponding configuration. Changes limited to ports, the admin path, or the log group require no confirmation.

Before rotating keys or switching storage, stop writes, back up the original configuration and data, and update credentials, migrate files, or drain the queue as appropriate. Check the new settings and run `make up CONFIRM_DATA_CHANGE="$PROJECT"` as a separate command. Set `PROJECT` to the full Compose project name, including any edition suffix. The command updates the record only after startup checks pass. You still need to migrate data and change database passwords yourself. Database name, instance, and volume checks remain in force. If startup fails, inspect the running containers and configuration. Restore the old configuration and restart, or correct the problem before confirming again.

## Restore and roll back

Use a checkout with the same edition, project name, and infrastructure images as the backup. Confirm the target project, available disk space, and that writes have stopped. Keeping existing volumes requires extra space. For a complete legacy installation with no deployment record, first take the offline backup described above. If the record is missing and both original and restored volumes exist, startup and backup refuse to guess which set is active. You can explicitly restore a verified backup into fresh volumes while keeping all existing volumes, but there is no automatic rollback point in this case. An existing installation's identity and credentials must match the backup. If the configuration is lost, recover the original file first. In an empty checkout, supply the original base name as `PROJECT_NAME` and avoid generating new credentials before the restore.

The example uses the default Full project. For Mini, set `PROJECT=goseed-mini`. A custom base name of `shop` gives `shop` or `shop-mini`. Set `BACKUP` to the backup directory to restore. The value of `CONFIRM` must exactly match the full project name.

```bash
PROJECT=goseed
make verify-backup BACKUP="$BACKUP"
make compose-down
make restore BACKUP="$BACKUP" CONFIRM="$PROJECT"
make preflight
make up
make status
```

Skip `compose-down` in a new checkout with no containers or configuration. For a custom project, for example, run `make restore PROJECT_NAME=shop BACKUP="$BACKUP" CONFIRM="$PROJECT"`. The restore recovers a missing environment file from the backup and preserves an existing one.

After restoring on a different host, check `LOG_GID` before the first `make preflight`. If the current user does not belong to the original log group on that machine, choose a non-root group the user belongs to. Run `id -G` to list available groups. Grant the selected group write access to existing log directories.

A restore unpacks data into fresh volumes and switches the deployment record only after all extraction and verification steps succeed. The original volumes remain intact. An interruption can leave inactive new volumes behind. Check the project, volume names, and deployment record before removing anything. After startup, verify administrator login, menu permissions, member accounts, jobs, and sample file downloads before reopening writes. Changes made to separate volume sets do not merge automatically.

Use `make restore BACKUP="$BACKUP" CONFIRM="$PROJECT" WITHOUT_ROLLBACK=1` only if the complete legacy volume set has no deployment record, the volumes are too damaged for a local backup, and you have confirmed a trusted backup on another host. This still verifies the backup and project ownership and keeps the damaged volumes. Automatic rollback to those volumes is unavailable. For restore, rollback, and adoption of legacy infrastructure, pass `CONFIRM` and `WITHOUT_ROLLBACK` directly on the current `make` command line.

To return to the complete volume set from before the restore, stop writes and save any data produced since the restore. Use the original configuration saved separately beforehand. Rollback checks the database names, accounts, token keys, namespace, and queue settings registered for the original volumes. You can switch back once if the original volumes are intact and their identity matches.

```bash
make compose-down
make restore-rollback CONFIRM="$PROJECT"
make preflight
make up
make status
```

Rollback selects only the volume set that was active immediately before the last restore. Match the code, images, configuration, and frontend to the chosen data version. Automatic rollback requires a previous deployment record.
