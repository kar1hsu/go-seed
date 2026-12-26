# Development and testing

[简体中文](development-guide.md) · **English**

Set up dependencies as described in [Local development](../../README.en.md#local-development) and run commands from the repository root. The project pins versions in [go.mod](../../go.mod) and the [tool manifest](../../tools/versions.env). `make tools` installs the generators under the project's `.tools/` directory. Before invoking a tool directly, check its version and `--help` output.

For a new feature, use [Service boundaries](architecture.en.md#service-boundaries) to establish data ownership, then choose a directory according to the [dependency rules](directory-structure.en.md#dependency-rules). The [member module example](new-module-guide.en.md) walks through development from the contract to the page.

Verify the user's identity, the calling service's identity, and access to the resource separately. Never trust user IDs, roles, or tracing headers supplied by a client without verification. Keep credentials, request and response bodies, and raw query strings out of access logs. See [Identity and data boundaries](architecture.en.md#identity-and-data-boundaries) and [Access logs](observability.en.md).

## Development commands

| Task | Command |
| --- | --- |
| List commands and check the local development environment | Run `make help` and `make doctor`. Missing [AI references](ai-development.en.md) produce a notice only. |
| Change one HTTP entry point | Run `make gen-api APP=admin` or `make gen-api APP=app`, followed by `make gen-web`. |
| Change one RPC service | Run `make gen-rpc DOMAIN=system` or `make gen-rpc DOMAIN=member`. |
| Add a page component or update API documentation | Run `make gen-web` to generate the page component list, Swagger 2 and OpenAPI 3 specifications, and TypeScript types. |
| Manage directories, pages, and buttons | Configure them in [Menu management](authorization.en.md#menu-management) in the admin panel, then grant access in Role management. |
| Generate all contracts and resources | Run `make gen`, review the changes, then run `make verify-gen`. |

The [generation script](../../scripts/gen.sh) reads the current module path with `go list -m` and consistently uses `--style go_zero` and [local templates](../../templates/goctl/README.md). To change import paths in the same repository, use [make new](../../README.en.md#use-your-own-go-module). For a new domain, set `go_package` to the full import path of its pb package. Use these commands to check the actual values for system.

```bash
go list -m
go list -f '{{.ImportPath}}' ./services/system/rpc/pb
grep '^option go_package' services/system/rpc/system.proto
```

For an interface change, edit the `.api` or `.proto` file first, then run the corresponding generator. Follow the [file ownership rules](directory-structure.en.md#ownership-of-generated-files) to preserve handwritten implementations. Let the generator update derived files and keep them under version control. Changes confined to business logic require no regeneration.

Run `make verify-gen` after changing tools, contracts, or templates. It runs generation repeatedly in a temporary copy to check for consistent output. It also adds a contract to verify that handwritten implementations survive regeneration and still compile.

## HTTP contracts

- The [admin API](../../apps/admin/api/README.md) uses `/admin-api/v1`, and the [member-facing API](../../apps/app/api/README.md) uses `/api/v1`. Import individual contracts into the entry point's `.api` file and organize handlers and logic by the group specified in `@server`.
- In the `.api` file, define the complete JSON response `{code,message,data,traceId}`. Handlers return that structure directly to avoid wrapping it twice. Error responses set `data` to `null`. OpenAPI reuses the error definition in `components.responses.Error`. File streams and health probes follow their own protocols.
- Represent IDs as decimal strings and timestamps as RFC 3339 in UTC. Express monetary amounts as integer minor units or fixed-point decimal strings and specify the currency. List responses include `items`, `total`, `page`, and `pageSize`. Represent empty arrays as `[]`.
- Successful queries typically return 200, creation returns 201, and requests accepted for asynchronous processing return 202. On updates, send the latest `revision` as specified by the contract. On conflict, fetch the data again. Never automatically replay a write request. See [Local member API calls](member-module.en.md#local-api-example) for sample requests and responses.

### Error handling

| Condition | HTTP | gRPC |
| --- | --- | --- |
| Invalid parameters | 400 | InvalidArgument |
| Missing authentication or revoked session | 401 | Unauthenticated |
| Insufficient permissions | 403 | PermissionDenied |
| Resource not found | 404 | NotFound |
| Duplicate creation or state conflict | 409 | AlreadyExists / FailedPrecondition / Aborted |
| Rate limit exceeded | 429 | ResourceExhausted |
| Dependency unavailable | 503 | Unavailable |
| Timeout | 504 | DeadlineExceeded |
| Request canceled | 408 | Canceled |
| Unknown internal error | 500 | Internal |

[pkg/xerr](../../pkg/xerr/error.go) maps each gRPC status to a stable HTTP status, a `100xxx` error code, and a public message. For example, `Aborted` maps to `409 / 100409`. Never expose raw database or RPC errors to clients. See [Observability](observability.en.md) to trace a request across services.

The API checks types, required fields, lengths, and ranges. The application layer checks state, uniqueness, permissions, and data ownership. If you use validator tags, make sure the request path actually runs the validator. Handle duplicate writes with idempotency keys, unique constraints, and transactions. Disabling a frontend button alone cannot guarantee idempotency.

## RPC and dependency wiring

Each domain's proto file defines one service, such as `System` in the `goseed.system.v1` package. Never reuse message field numbers. Mark deleted fields as reserved. Favor backward-compatible additions. For rolling upgrades across services, support existing callers first, then switch the callers over.

Name RPC methods after business use cases. Avoid generic methods such as `Execute(action, json)`. Expose only the data required for the use case and keep GORM structs internal. The API and worker pass through the original context so that cancellation and deadlines propagate to the database, Redis, and downstream services.

Wire dependencies in each process's `NewServiceContext`. Shared resource constructors can help with setup. Business code receives its dependencies and leaves connection setup to the process. Use narrow interfaces or fakes to substitute dependencies in tests. Avoid runtime service locators.

## Database and jobs

Start each migration filename with a five-digit version number, as in `00012_setting_dictionary.sql`. Once released, leave applied migrations unchanged and make corrections in a new migration. Use a BIGINT primary key unique within the domain by default. Choose a dedicated scheme for globally unique IDs only when the business needs them across domains.

Repository interfaces accept a context. Use allowlists for pagination and sorting fields. Apply soft deletion only where the business requires it. The application layer owns transactions. Keep external RPC calls and slow jobs outside long-running database transactions.

The [job registry](../../services/internal/jobs/registry.go) assembles entry points from all domains. To add a job to an existing domain, first declare a versioned type and implement its handler in that domain. See [Extension and verification](files-and-tasks.en.md#extending-and-testing-tasks). Deploy a worker that understands the new message before enabling the corresponding producers and schedule sources.

Consumers must validate the payload version and required fields and distinguish retryable failures from permanent ones. A job succeeds when its business operation has completed. A handler returning nil alone is insufficient. Retain the state and failure reason when a job runs out of retries. Provide a way to retry that checks permissions and records an audit entry. Use a stable idempotency key or a business state machine for operations with external side effects.

## Admin panel

Use the [shared HTTP client](../../web/admin/src/lib/http.ts) and generated types. Follow the [admin panel UI guidelines](admin-ui.en.md) for shared list components and request state management so stale responses cannot overwrite fresh state after a page or account switch. When adding a page, update the [component allowlist and permissions](authorization.en.md#menu-management) in the same change. See [Browser behavior](authentication.en.md#browser-behavior) for session restoration and refresh policies.

## Verification requirements

For documentation changes, check links, commands, API examples, and directories. After implementing a business feature, run `make check test build` and review responses, error codes, and API documentation. Format Go changes with `gofmt` first. Run `go mod tidy` when dependencies change. For concurrency changes, also run `go test -race ./pkg/... ./apps/... ./services/...`.

Run tests that depend on external systems in a development or isolated environment. Keep tests that create records or interrupt processes away from production data. Read the [deployment guide](deployment.en.md) before deploying or upgrading.

| Command | Requirements and coverage |
| --- | --- |
| `make check` | Requires the toolchain and web dependencies. Checks resource declarations, formatting, module boundaries, documentation links, vet results, frontend types and formatting, and repeatable generation. |
| `make test` | Runs Python script tests, Go unit tests, and frontend regression tests. Application services can stay offline. The full module replacement test requires the pinned generators. |
| `make build` | Builds the six services and probe into `bin/` and the admin panel into `web/admin/dist/`. |
| `make test-ui` | Run `make browser-tools` first to install a browser in the project. The test builds the admin panel and checks interactions against mock APIs. |
| `make test-deployment` | Requires local Docker. Uses an isolated temporary project to test fresh installation, data retention, rollback after failure, and backup and restore. |
| `make acceptance` | Runs checks, tests, builds, browser acceptance tests, and a real deployment rehearsal in sequence according to the [release baseline](release.en.md#release-checklist). |
| `make smoke` | Requires the APIs, RPC services, job processes, and their dependencies to be running. Checks responses and readiness. |
| `make test-auth`, `make test-rbac`, `make test-member` | Initialize and migrate this edition's development environment first. Authentication, role, and member tests use separate temporary databases to cover sessions, permissions and jobs, and member concurrency and transactions, respectively. |
| `make auth-smoke`, `make rbac-smoke`, `make member-smoke` | Requires this edition's APIs and services to be running. Creates test accounts or business records. Permission checks also trigger uploads, exports, and retries. |
| `make test-storage` | Checks local storage and the S3 protocol. A separate S3 instance is [optional](files-and-tasks.en.md#extending-and-testing-tasks). |
| `make test-runtime` | Requires Go and Docker. Checks Distroless runtime images, time zones, permissions, and the probe. |
| `make test-observability` | Uses an isolated temporary Compose project to check sampling, privacy, and shutdown behavior. |
| `make observability-smoke` | Requires the observability stack started with `make observability-up` and the entire application request path to be running with the default baseline sampling rate. |
| `make test-task-recovery` | Starts two workers and two schedulers in an isolated temporary Compose project to test dependency failures, interrupted execution, and lease takeover. |
